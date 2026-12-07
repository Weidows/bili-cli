package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/weidows/bili-cli/internal/auth"
	"github.com/weidows/bili-cli/internal/biliapi"
)

// Version is injected at build time when desired.
var Version = "0.7.1"

type credMode int

const (
	modeOptional credMode = iota
	modeRead
	modeWrite
)

// App carries global state shared by all commands.
type App struct {
	Out io.Writer
	Err io.Writer
	In  io.Reader
	Ctx context.Context

	Verbose   bool
	JSONFlag  bool
	YAMLFlag  bool
	Cookie    string
	NoBrowser bool
	ConfigDir string
	Timeout   time.Duration

	Format string

	// API hosts are overridable for tests and local mocking.
	apiBase     string
	vcBase      string
	memberBase  string
	commentBase string

	Store  *auth.Store
	Device *auth.Device

	credMu       sync.Mutex
	cred         *auth.Credential
	savedNoCSRF  bool
	browserTried bool
	clientMu     sync.Mutex
	clientCache  *biliapi.Client
	clientCred   *auth.Credential
}

func newApp() *App {
	return &App{
		Out:     os.Stdout,
		Err:     os.Stderr,
		In:      os.Stdin,
		Timeout: 30 * time.Second,
	}
}

func (a *App) prepare() error {
	if err := a.resolveFormat(); err != nil {
		return err
	}
	if a.Timeout <= 0 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--timeout 必须大于 0")
	}
	store, err := auth.DefaultStore()
	if err != nil {
		return biliapi.NewError(biliapi.KindInternal, "%v", err)
	}
	if strings.TrimSpace(a.ConfigDir) != "" {
		store = &auth.Store{Dir: a.ConfigDir}
	}
	if migrated, merr := store.MigrateLegacy(); merr != nil {
		a.logf("迁移旧配置失败: %v", merr)
	} else if migrated {
		a.logf("旧配置已从 %s 迁移到 %s", store.LegacyDir, store.Dir)
	}
	a.Store = store
	a.Device = store.LoadDevice()
	return nil
}

func (a *App) logf(format string, args ...any) {
	if a.Verbose {
		fmt.Fprintf(a.Err, "[debug] "+format+"\n", args...)
	}
}

// client returns a cached API client bound to the given credential.
func (a *App) client(cred *auth.Credential) *biliapi.Client {
	a.clientMu.Lock()
	defer a.clientMu.Unlock()
	if a.clientCache != nil && a.clientCred == cred {
		return a.clientCache
	}
	c := biliapi.New(biliapi.Options{
		BaseURL:     a.apiBase,
		VCURL:       a.vcBase,
		MemberURL:   a.memberBase,
		CommentURL:  a.commentBase,
		Credential:  cred,
		Device:      a.Device,
		DeviceStore: a.Store,
		HTTPClient:  &http.Client{Timeout: a.Timeout},
		Verbose:     a.Verbose,
		Logf:        a.logf,
	})
	a.clientCache = c
	a.clientCred = cred
	return c
}

// credential resolves a credential according to mode. modeOptional never
// touches the network or scans browsers; read/write may import browser cookies
// once when no saved credential is available.
func (a *App) credential(mode credMode) (*auth.Credential, error) {
	a.credMu.Lock()
	defer a.credMu.Unlock()
	if a.cred != nil {
		return a.cred, nil
	}

	rawCookie := strings.TrimSpace(a.Cookie)
	if rawCookie == "" {
		rawCookie = strings.TrimSpace(os.Getenv("BILI_COOKIE"))
	}
	if rawCookie != "" {
		cred := auth.ParseCookieString(rawCookie)
		if !cred.HasSession() {
			return nil, biliapi.NewError(biliapi.KindInvalidInput, "--cookie 中缺少 SESSDATA")
		}
		cred.Source = "flag"
		a.cred = cred
		return cred, nil
	}

	saved, err := a.Store.Load()
	if err != nil {
		a.logf("读取保存的凭证失败: %v", err)
		saved = nil
	}
	if saved != nil {
		if mode != modeWrite || saved.HasWrite() {
			if a.savedCredentialIsStale(saved) && mode != modeOptional {
				ok, indeterminate := a.validateCredential(a.ctx(), saved)
				if ok || indeterminate {
					a.cred = saved
					return saved, nil
				}
				a.logf("保存的凭证已失效，将尝试浏览器 Cookie")
				saved = nil
			} else {
				a.cred = saved
				return saved, nil
			}
		} else {
			a.savedNoCSRF = true
			a.logf("保存的凭证缺少 bili_jct，尝试从浏览器获取完整 Cookie")
		}
	}

	if mode == modeOptional || a.NoBrowser {
		return saved, nil
	}
	if a.browserTried {
		return saved, nil
	}
	a.browserTried = true

	imp := auth.ImportFromBrowsers()
	for _, w := range imp.Warnings {
		a.logf("Cookie 导入警告: %s", w)
	}
	if imp.Browser == "" || strings.TrimSpace(imp.Cookies["SESSDATA"]) == "" {
		a.logf("未在本地浏览器中找到 B 站登录 Cookie")
		return saved, nil
	}
	cred := auth.CredentialFromCookies(imp.Cookies)
	cred.Source = "browser:" + imp.Browser
	if mode == modeWrite && !cred.HasWrite() {
		a.logf("%s 中的 Cookie 缺少 bili_jct，无法写操作", imp.Browser)
		return saved, nil
	}
	ok, indeterminate := a.validateCredential(a.ctx(), cred)
	if !ok {
		if indeterminate {
			a.cred = cred
			return cred, nil
		}
		a.logf("%s 中的 Cookie 已失效", imp.Browser)
		return saved, nil
	}
	if err := a.Store.Save(cred); err != nil {
		a.logf("保存导入凭证失败: %v", err)
	} else {
		a.logf("已从 %s 导入并保存登录凭证", imp.Browser)
	}
	a.cred = cred
	return cred, nil
}

func (a *App) ctx() context.Context {
	if a.Ctx != nil {
		return a.Ctx
	}
	return context.Background()
}

func (a *App) savedCredentialIsStale(cred *auth.Credential) bool {
	if cred.SavedAt <= 0 {
		return true
	}
	return time.Since(time.Unix(cred.SavedAt, 0)) > 7*24*time.Hour
}

// validateCredential calls nav. The second return value reports that the
// network failed, in which case callers may keep using the credential.
func (a *App) validateCredential(ctx context.Context, cred *auth.Credential) (bool, bool) {
	nav, err := a.client(cred).Nav(ctx)
	if err != nil {
		if biliapi.IsKind(err, biliapi.KindNetwork) || biliapi.IsKind(err, biliapi.KindRateLimited) {
			a.logf("凭证校验未完成: %v", err)
			return false, true
		}
		a.logf("凭证校验失败: %v", err)
		return false, false
	}
	return nav.IsLogin, false
}

func (a *App) requireLogin(write bool) (*auth.Credential, error) {
	mode := modeRead
	if write {
		mode = modeWrite
	}
	cred, err := a.credential(mode)
	if err != nil {
		return nil, err
	}
	if cred == nil || !cred.HasSession() {
		return nil, biliapi.NewError(biliapi.KindNotAuthenticated, "未登录，请运行 bili login（或使用 --cookie）")
	}
	if write && !cred.HasWrite() {
		if a.savedNoCSRF {
			return nil, biliapi.NewError(biliapi.KindPermissionDenied, "当前登录凭证缺少 bili_jct，无法执行写操作；请运行 bili login 重新登录")
		}
		return nil, biliapi.NewError(biliapi.KindPermissionDenied, "当前凭证不支持写操作（缺少 bili_jct），请运行 bili login 重新登录")
	}
	return cred, nil
}

// resolveUID accepts a numeric UID or searches for the first matching user.
func (a *App) resolveUID(ctx context.Context, arg string) (int64, error) {
	if uid, ok := parseUID(arg); ok {
		return uid, nil
	}
	cred, _ := a.credential(modeOptional)
	users, err := a.client(cred).SearchUsers(ctx, arg, 1)
	if err != nil {
		return 0, err
	}
	if len(users) == 0 {
		return 0, biliapi.NewError(biliapi.KindNotFound, "未找到用户: %s", arg)
	}
	fmt.Fprintf(a.Err, "🔍 匹配到: %s (UID: %d)\n", users[0].Name, users[0].Mid)
	return users[0].Mid, nil
}

// resolveVideoInfo resolves a BV/av/URL input to canonical video metadata.
func (a *App) resolveVideoInfo(ctx context.Context, c *biliapi.Client, input string) (*biliapi.VideoDetail, string, error) {
	bvid, err := c.ResolveVideo(ctx, input)
	if err != nil {
		return nil, "", err
	}
	info, err := c.VideoInfo(ctx, bvid)
	if err != nil {
		return nil, bvid, err
	}
	return info, bvid, nil
}

// confirm asks for confirmation when stdin is interactive.
func (a *App) confirm(prompt string) (bool, error) {
	if !isTTYReader(a.In) {
		return false, biliapi.NewError(biliapi.KindInvalidInput, "非交互模式，请添加 --yes 跳过确认")
	}
	fmt.Fprintf(a.Err, "%s [y/N] ", prompt)
	reader := bufio.NewReader(a.In)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, biliapi.NewError(biliapi.KindInternal, "读取确认输入失败: %v", err)
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes", "是":
		return true, nil
	}
	return false, nil
}
