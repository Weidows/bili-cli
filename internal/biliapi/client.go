package biliapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/weidows/bili-cli/internal/auth"
)

const (
	// DefaultBaseURL is the main API host.
	DefaultBaseURL = "https://api.bilibili.com"
	// DefaultWarmupURL is visited once to obtain anonymous fingerprint cookies.
	DefaultWarmupURL = "https://www.bilibili.com/"
	// DefaultUserAgent mimics a current desktop Chrome build.
	DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	// DefaultVCURL hosts legacy/adjacent APIs (dynamic actions, message center).
	DefaultVCURL = "https://api.vc.bilibili.com"
	// DefaultMemberURL hosts creator-center APIs.
	DefaultMemberURL = "https://member.bilibili.com"
	// DefaultCommentURL hosts the fallback XML danmaku endpoint.
	DefaultCommentURL = "https://comment.bilibili.com"

	defaultTimeout    = 30 * time.Second
	maxResponseBytes  = 8 << 20
	wbiKeyTTL         = 6 * time.Hour
	defaultRetries    = 2
	webReferer        = "https://www.bilibili.com/"
	spaceReferer      = "https://space.bilibili.com/"
	dynamicReferer    = "https://t.bilibili.com/"
	retryBaseInterval = 400 * time.Millisecond
)

// Options configures a Client.
type Options struct {
	BaseURL     string
	VCURL       string
	MemberURL   string
	CommentURL  string
	HTTPClient  *http.Client
	Credential  *auth.Credential
	Device      *auth.Device
	DeviceStore *auth.Store
	UserAgent   string
	Verbose     bool
	Logf        func(format string, args ...any)
	Retries     int
}

// Client is an authenticated Bilibili web API client. It handles WBI signing,
// anonymous fingerprint cookies, CSRF tokens and error normalization.
type Client struct {
	baseURL     string
	vcURL       string
	memberURL   string
	commentURL  string
	http        *http.Client
	cred        *auth.Credential
	device      *auth.Device
	deviceStore *auth.Store
	ua          string
	verbose     bool
	logf        func(format string, args ...any)
	retries     int

	deviceMu    sync.Mutex
	deviceReady bool

	wbiMu  sync.Mutex
	wbiImg string
	wbiSub string
	wbiAt  time.Time
}

// New creates a client with sane defaults.
func New(opts Options) *Client {
	baseURL := strings.TrimRight(opts.BaseURL, "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	vcURL := strings.TrimRight(opts.VCURL, "/")
	if vcURL == "" {
		vcURL = DefaultVCURL
	}
	memberURL := strings.TrimRight(opts.MemberURL, "/")
	if memberURL == "" {
		memberURL = DefaultMemberURL
	}
	commentURL := strings.TrimRight(opts.CommentURL, "/")
	if commentURL == "" {
		commentURL = DefaultCommentURL
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultTimeout}
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = DefaultUserAgent
	}
	logf := opts.Logf
	if logf == nil {
		logf = func(string, ...any) {}
	}
	retries := opts.Retries
	if retries < 0 {
		retries = 0
	}
	if opts.Retries == 0 {
		retries = defaultRetries
	}
	device := opts.Device
	if device == nil {
		device = &auth.Device{}
	}
	if opts.Credential != nil {
		if device.Buvid3 == "" {
			device.Buvid3 = opts.Credential.Buvid3
		}
		if device.Buvid4 == "" {
			device.Buvid4 = opts.Credential.Buvid4
		}
	}
	return &Client{
		baseURL:     baseURL,
		vcURL:       vcURL,
		memberURL:   memberURL,
		commentURL:  commentURL,
		http:        hc,
		cred:        opts.Credential,
		device:      device,
		deviceStore: opts.DeviceStore,
		ua:          ua,
		verbose:     opts.Verbose,
		logf:        logf,
		retries:     retries,
	}
}

// Credential returns the client credential (may be nil).
func (c *Client) Credential() *auth.Credential { return c.cred }

// SetCredential replaces the credential used for subsequent requests.
func (c *Client) SetCredential(cred *auth.Credential) {
	c.cred = cred
	if cred == nil {
		return
	}
	if c.device.Buvid3 == "" {
		c.device.Buvid3 = cred.Buvid3
	}
	if c.device.Buvid4 == "" {
		c.device.Buvid4 = cred.Buvid4
	}
}

// UserAgent exposes the UA (used by audio downloads).
func (c *Client) UserAgent() string { return c.ua }

// CookieHeader exposes the Cookie header used for API requests. Audio CDN
// requests use the same session for premium streams.
func (c *Client) CookieHeader() string { return c.cookieHeader() }

// HTTPClientLong returns a client suitable for large downloads.
func (c *Client) HTTPClientLong() *http.Client {
	return &http.Client{Timeout: 0}
}

type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Msg     string          `json:"msg"`
	TTL     int             `json:"ttl"`
	Data    json.RawMessage `json:"data"`
}

type requestMeta struct {
	WBI     bool
	Referer string
	Origin  string
}

// Get performs a public GET request.
func (c *Client) Get(ctx context.Context, path string, params map[string]string) (json.RawMessage, error) {
	return c.get(ctx, path, params, requestMeta{Referer: webReferer})
}

// GetWBI performs a WBI-signed GET request, refreshing keys once on -352.
func (c *Client) GetWBI(ctx context.Context, path string, params map[string]string) (json.RawMessage, error) {
	return c.get(ctx, path, params, requestMeta{WBI: true, Referer: webReferer})
}

// GetWBIWith performs a WBI-signed GET with custom headers.
func (c *Client) GetWBIWith(ctx context.Context, path string, params map[string]string, meta requestMeta) (json.RawMessage, error) {
	meta.WBI = true
	if meta.Referer == "" {
		meta.Referer = webReferer
	}
	return c.get(ctx, path, params, meta)
}

// GetURL performs a GET against an absolute URL (vc/member/comment hosts) with
// the same cookies and headers as regular API calls.
func (c *Client) GetURL(ctx context.Context, fullURL string, params map[string]string, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	q := EncodeQuery(params)
	u := fullURL
	if q != "" {
		u += "?" + q
	}
	env, err := c.fetch(ctx, http.MethodGet, u, nil, "", meta)
	if err != nil {
		return nil, err
	}
	return c.check(env)
}

// getRawURL fetches a non-JSON response (XML danmaku) and returns the body plus
// its Content-Encoding. The caller handles decompression.
func (c *Client) getRawURL(ctx context.Context, fullURL string, meta requestMeta) ([]byte, string, error) {
	c.ensureDevice(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, "", NewError(KindInternal, "构造请求失败: %v", err).Wrap(err)
	}
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	referer := meta.Referer
	if referer == "" {
		referer = webReferer
	}
	req.Header.Set("Referer", referer)
	if ck := c.cookieHeader(); ck != "" {
		req.Header.Set("Cookie", ck)
	}
	c.logf("GET %s", trimForLog(fullURL))
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", NewError(KindNetwork, "网络请求失败: %v", err).Wrap(err)
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if readErr != nil {
		return nil, "", NewError(KindNetwork, "读取响应失败: %v", readErr).Wrap(readErr)
	}
	if resp.StatusCode == http.StatusPreconditionFailed || resp.StatusCode == http.StatusTooManyRequests {
		return nil, "", NewError(KindRateLimited, "B站风控拦截 (HTTP %d)，请稍后重试", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", NewError(KindUpstream, "B站返回 HTTP %d", resp.StatusCode)
	}
	c.logf("← %d (%d bytes)", resp.StatusCode, len(data))
	return data, resp.Header.Get("Content-Encoding"), nil
}

func (c *Client) get(ctx context.Context, path string, params map[string]string, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	attempts := 1
	if meta.WBI {
		attempts = 2
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		query, err := c.query(ctx, params, meta.WBI)
		if err != nil {
			return nil, err
		}
		u := c.baseURL + path
		if query != "" {
			u += "?" + query
		}
		env, err := c.fetch(ctx, http.MethodGet, u, nil, "", meta)
		if err != nil {
			if meta.WBI && attempt == 0 && isStaleWBI(err) {
				c.invalidateWBI()
				lastErr = err
				continue
			}
			return nil, err
		}
		data, err := c.check(env)
		if err != nil {
			if meta.WBI && attempt == 0 && isStaleWBI(err) {
				c.invalidateWBI()
				lastErr = err
				continue
			}
			return nil, err
		}
		if meta.WBI && attempt == 0 && hasVoucher(data) {
			c.invalidateWBI()
			lastErr = NewError(KindUpstream, "WBI 签名被拒绝，正在重试")
			continue
		}
		return data, nil
	}
	if lastErr == nil {
		lastErr = NewError(KindUpstream, "WBI 请求失败")
	}
	return nil, lastErr
}

// PostForm sends an authenticated form POST with CSRF included by callers.
func (c *Client) PostForm(ctx context.Context, path string, form map[string]string, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	body := encodeForm(form)
	return c.postURL(ctx, c.baseURL+path, body, "application/x-www-form-urlencoded", meta)
}

// PostFormURL sends a form POST to an absolute URL (e.g. api.vc.bilibili.com).
func (c *Client) PostFormURL(ctx context.Context, fullURL string, form map[string]string, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	return c.postURL(ctx, fullURL, encodeForm(form), "application/x-www-form-urlencoded", meta)
}

// PostFormURLWBI sends a form POST with a WBI-signed query to an absolute URL.
func (c *Client) PostFormURLWBI(ctx context.Context, fullURL string, queryParams map[string]string, form map[string]string, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	q, err := c.query(ctx, queryParams, true)
	if err != nil {
		return nil, err
	}
	u := fullURL
	if q != "" {
		u += "?" + q
	}
	return c.postURL(ctx, u, encodeForm(form), "application/x-www-form-urlencoded", meta)
}

// PostJSONURL sends an authenticated JSON POST to an absolute URL.
func (c *Client) PostJSONURL(ctx context.Context, fullURL string, payload any, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, NewError(KindInternal, "序列化请求失败: %v", err).Wrap(err)
	}
	return c.postURL(ctx, fullURL, string(b), "application/json", meta)
}

// PostJSON sends an authenticated JSON POST.
func (c *Client) PostJSON(ctx context.Context, path string, payload any, meta requestMeta) (json.RawMessage, error) {
	c.ensureDevice(ctx)
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, NewError(KindInternal, "序列化请求失败: %v", err).Wrap(err)
	}
	return c.postURL(ctx, c.baseURL+path, string(b), "application/json", meta)
}

func (c *Client) postURL(ctx context.Context, u, body, contentType string, meta requestMeta) (json.RawMessage, error) {
	env, err := c.fetch(ctx, http.MethodPost, u, []byte(body), contentType, meta)
	if err != nil {
		return nil, err
	}
	return c.check(env)
}

func (c *Client) check(env *envelope) (json.RawMessage, error) {
	if env.Code == 0 {
		return env.Data, nil
	}
	msg := env.Message
	if msg == "" {
		msg = env.Msg
	}
	return nil, mapUpstreamCode(env.Code, msg)
}

func (c *Client) query(ctx context.Context, params map[string]string, wbi bool) (string, error) {
	if !wbi {
		return EncodeQuery(params), nil
	}
	img, sub, err := c.wbiKeys(ctx)
	if err != nil {
		return "", err
	}
	return SignParams(params, img, sub, time.Now().Unix())
}

func (c *Client) wbiKeys(ctx context.Context) (string, string, error) {
	c.wbiMu.Lock()
	if c.wbiImg != "" && c.wbiSub != "" && time.Since(c.wbiAt) < wbiKeyTTL {
		img, sub := c.wbiImg, c.wbiSub
		c.wbiMu.Unlock()
		return img, sub, nil
	}
	c.wbiMu.Unlock()

	env, err := c.fetch(ctx, http.MethodGet, c.baseURL+"/x/web-interface/nav", nil, "", requestMeta{Referer: webReferer})
	if err != nil {
		return "", "", err
	}
	var nav struct {
		WbiImg struct {
			ImgURL string `json:"img_url"`
			SubURL string `json:"sub_url"`
		} `json:"wbi_img"`
	}
	if len(env.Data) > 0 {
		_ = json.Unmarshal(env.Data, &nav)
	}
	img := urlFileKey(nav.WbiImg.ImgURL)
	sub := urlFileKey(nav.WbiImg.SubURL)
	if img == "" || sub == "" {
		return "", "", mapUpstreamCode(env.Code, firstNonEmpty(env.Message, env.Msg, "无法获取 WBI 密钥"))
	}
	c.wbiMu.Lock()
	c.wbiImg, c.wbiSub, c.wbiAt = img, sub, time.Now()
	c.wbiMu.Unlock()
	c.logf("WBI 密钥已刷新 (%s...)", img[:min(8, len(img))])
	return img, sub, nil
}

func (c *Client) invalidateWBI() {
	c.wbiMu.Lock()
	c.wbiImg, c.wbiSub, c.wbiAt = "", "", time.Time{}
	c.wbiMu.Unlock()
}

func (c *Client) ensureDevice(ctx context.Context) {
	c.deviceMu.Lock()
	defer c.deviceMu.Unlock()
	if c.deviceReady {
		return
	}
	c.deviceReady = true
	if err := c.device.Ensure(ctx, c.http, c.ua); err != nil {
		c.logf("指纹 Cookie: %v", err)
		return
	}
	if c.deviceStore != nil {
		_ = c.deviceStore.SaveDevice(c.device)
	}
	c.logf("指纹 Cookie 就绪 (buvid3=%s...)", shortSecret(c.device.Buvid3))
}

func (c *Client) cookieHeader() string {
	seen := map[string]bool{}
	parts := make([]string, 0, 8)
	add := func(k, v string) {
		if k == "" || v == "" || seen[k] {
			return
		}
		seen[k] = true
		parts = append(parts, k+"="+v)
	}
	if c.cred != nil {
		for _, kv := range c.cred.Cookies() {
			add(kv[0], kv[1])
		}
		add("buvid3", c.cred.Buvid3)
		add("buvid4", c.cred.Buvid4)
	}
	if c.device != nil {
		for _, kv := range c.device.Cookies() {
			add(kv[0], kv[1])
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Client) fetch(ctx context.Context, method, u string, body []byte, contentType string, meta requestMeta) (*envelope, error) {
	var lastErr error
	attempts := c.retries + 1
	if method != http.MethodGet {
		// Never retry writes: a duplicate coin/dynamic would be harmful.
		attempts = 1
	}
	for attempt := 0; attempt < attempts; attempt++ {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, reader)
		if err != nil {
			return nil, NewError(KindInternal, "构造请求失败: %v", err).Wrap(err)
		}
		req.Header.Set("User-Agent", c.ua)
		req.Header.Set("Accept", "application/json, text/plain, */*")
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		referer := meta.Referer
		if referer == "" {
			referer = webReferer
		}
		req.Header.Set("Referer", referer)
		if meta.Origin != "" {
			req.Header.Set("Origin", meta.Origin)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if ck := c.cookieHeader(); ck != "" {
			req.Header.Set("Cookie", ck)
		}

		c.logf("%s %s", method, trimForLog(u))
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, NewError(KindNetwork, "请求已取消: %v", ctx.Err()).Wrap(err)
			}
			lastErr = NewError(KindNetwork, "网络请求失败: %v", err).Wrap(err)
			if attempt < attempts-1 {
				_ = sleepContext(ctx, retryBaseInterval*time.Duration(attempt+1))
				continue
			}
			return nil, lastErr
		}

		data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
		resp.Body.Close()
		if readErr != nil {
			lastErr = NewError(KindNetwork, "读取响应失败: %v", readErr).Wrap(readErr)
			if attempt < attempts-1 {
				_ = sleepContext(ctx, retryBaseInterval*time.Duration(attempt+1))
				continue
			}
			return nil, lastErr
		}

		switch {
		case resp.StatusCode == http.StatusPreconditionFailed, resp.StatusCode == http.StatusTooManyRequests:
			return nil, NewError(KindRateLimited, "B站风控拦截 (HTTP %d)，请稍后重试或减少请求频率", resp.StatusCode)
		case resp.StatusCode >= 500:
			lastErr = NewError(KindUpstream, "B站服务异常 (HTTP %d)", resp.StatusCode)
			if attempt < attempts-1 {
				_ = sleepContext(ctx, retryBaseInterval*time.Duration(attempt+1))
				continue
			}
			return nil, lastErr
		case resp.StatusCode >= 400 && !json.Valid(data):
			return nil, NewError(KindUpstream, "B站返回 HTTP %d: %s", resp.StatusCode, snippet(data))
		}

		var env envelope
		if err := json.Unmarshal(data, &env); err != nil {
			return nil, NewError(KindUpstream, "解析 B站响应失败 (HTTP %d): %s", resp.StatusCode, snippet(data))
		}
		c.logf("← %d code=%d", resp.StatusCode, env.Code)
		return &env, nil
	}
	if lastErr == nil {
		lastErr = NewError(KindNetwork, "网络请求失败")
	}
	return nil, lastErr
}

func hasVoucher(data json.RawMessage) bool {
	if len(data) == 0 || len(data) > 512 {
		return false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(data, &m) != nil {
		return false
	}
	_, ok := m["v_voucher"]
	return ok
}

func isStaleWBI(err error) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Code == -352
	}
	return false
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func encodeForm(form map[string]string) string {
	// url.Values.Encode sorts keys and is the correct format for form bodies.
	var b strings.Builder
	first := true
	for _, k := range sortedKeys(form) {
		if !first {
			b.WriteByte('&')
		}
		first = false
		b.WriteString(EncodeURIComponent(k))
		b.WriteByte('=')
		b.WriteString(EncodeURIComponent(form[k]))
	}
	return b.String()
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Insertion sort keeps this dependency-free and the maps are tiny.
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func urlFileKey(raw string) string {
	if raw == "" {
		return ""
	}
	if i := strings.LastIndexByte(raw, '/'); i >= 0 {
		raw = raw[i+1:]
	}
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		raw = raw[:i]
	}
	return raw
}

func trimForLog(u string) string {
	if len(u) > 180 {
		return u[:180] + "..."
	}
	return u
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 160 {
		s = s[:160] + "..."
	}
	if s == "" {
		return "<empty>"
	}
	return s
}

func shortSecret(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8]
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
