package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
)

const (
	qrGenerateURL = "https://passport.bilibili.com/x/passport-login/web/qrcode/generate"
	qrPollURL     = "https://passport.bilibili.com/x/passport-login/web/qrcode/poll"
)

// QR login polling states returned by the passport API.
const (
	qrStateSuccess     = 0
	qrStateExpired     = 86038
	qrStateScanned     = 86090
	qrStateWaitingScan = 86101
	qrDefaultTimeout   = 180 * time.Second
	qrDefaultPollEvery = 2 * time.Second
	qrDefaultUserAgent = defaultExploreUA
	qrPassportOrigin   = "https://passport.bilibili.com"
	qrLoginPageReferer = "https://www.bilibili.com/"
)

// QRLoginOptions controls the interactive QR login flow.
type QRLoginOptions struct {
	// HTTP is optional; a cookie-jar client is created when nil.
	HTTP *http.Client
	// OnQRCode receives the URL that must be encoded into a QR code.
	OnQRCode func(loginURL string)
	// OnScanned is called once when the phone has scanned the code.
	OnScanned func()
	// OnWaiting is called after each "not scanned yet" poll (may be nil).
	OnWaiting func()
	Interval  time.Duration
	Timeout   time.Duration
	UserAgent string
}

type qrGenerateResponse struct {
	Code int `json:"code"`
	Data struct {
		URL       string `json:"url"`
		QRCodeKey string `json:"qrcode_key"`
	} `json:"data"`
	Message string `json:"message"`
}

type qrPollResponse struct {
	Code int `json:"code"`
	Data struct {
		URL          string `json:"url"`
		RefreshToken string `json:"refresh_token"`
		Timestamp    int64  `json:"timestamp"`
		Code         int    `json:"code"`
		Message      string `json:"message"`
	} `json:"data"`
	Message string `json:"message"`
}

// QRLogin performs the web QR-code login flow and returns the resulting
// credential. The caller is responsible for saving it.
func QRLogin(ctx context.Context, opts QRLoginOptions) (*Credential, error) {
	hc := opts.HTTP
	if hc == nil {
		jar, _ := cookiejar.New(nil)
		hc = &http.Client{Jar: jar, Timeout: 15 * time.Second}
	}
	interval := opts.Interval
	if interval <= 0 {
		interval = qrDefaultPollEvery
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = qrDefaultTimeout
	}
	ua := opts.UserAgent
	if ua == "" {
		ua = qrDefaultUserAgent
	}

	gen, err := qrGenerate(ctx, hc, ua)
	if err != nil {
		return nil, err
	}
	if opts.OnQRCode != nil {
		opts.OnQRCode(gen.Data.URL)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	scanned := false

	for {
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return nil, fmt.Errorf("二维码已过期，请重新运行 bili login")
			}
			return nil, ctx.Err()
		case <-ticker.C:
		}

		poll, resp, err := qrPoll(ctx, hc, ua, gen.Data.QRCodeKey)
		if err != nil {
			return nil, err
		}
		switch poll.Data.Code {
		case qrStateSuccess:
			return credentialFromJar(hc, resp)
		case qrStateWaitingScan:
			if scanned {
				scanned = false
			}
			if opts.OnWaiting != nil {
				opts.OnWaiting()
			}
		case qrStateScanned:
			if !scanned {
				scanned = true
				if opts.OnScanned != nil {
					opts.OnScanned()
				}
			}
		case qrStateExpired:
			return nil, fmt.Errorf("二维码已过期，请重新运行 bili login")
		default:
			return nil, fmt.Errorf("登录失败: [%d] %s", poll.Data.Code, poll.Data.Message)
		}
	}
}

func qrGenerate(ctx context.Context, hc *http.Client, ua string) (*qrGenerateResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qrGenerateURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", qrLoginPageReferer)
	req.Header.Set("Origin", qrPassportOrigin)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("获取登录二维码失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读取二维码响应失败: %w", err)
	}
	var out qrGenerateResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("解析二维码响应失败: %w", err)
	}
	if out.Code != 0 || out.Data.QRCodeKey == "" || out.Data.URL == "" {
		return nil, fmt.Errorf("获取登录二维码失败: [%d] %s", out.Code, firstNonEmpty(out.Message, "未知错误"))
	}
	return &out, nil
}

func qrPoll(ctx context.Context, hc *http.Client, ua, key string) (*qrPollResponse, *http.Response, error) {
	u := qrPollURL + "?qrcode_key=" + url.QueryEscape(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", qrLoginPageReferer)
	req.Header.Set("Origin", qrPassportOrigin)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("轮询登录状态失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("读取登录状态失败: %w", err)
	}
	var out qrPollResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, nil, fmt.Errorf("解析登录状态失败: %w", err)
	}
	if out.Code != 0 {
		return nil, nil, fmt.Errorf("登录失败: [%d] %s", out.Code, firstNonEmpty(out.Message, "未知错误"))
	}
	return &out, resp, nil
}

func credentialFromJar(hc *http.Client, resp *http.Response) (*Credential, error) {
	cookies := map[string]string{}
	if hc.Jar != nil {
		for _, u := range []string{"https://www.bilibili.com/", "https://passport.bilibili.com/", "https://api.bilibili.com/"} {
			parsed, err := url.Parse(u)
			if err != nil {
				continue
			}
			for _, ck := range hc.Jar.Cookies(parsed) {
				cookies[ck.Name] = ck.Value
			}
		}
	}
	if resp != nil {
		for _, ck := range resp.Cookies() {
			cookies[ck.Name] = ck.Value
		}
	}
	cred := CredentialFromCookies(cookies)
	if !cred.HasSession() {
		return nil, fmt.Errorf("登录成功但未获取到 SESSDATA，请重试或改用 --cookie 传入浏览器 Cookie")
	}
	cred.Source = "qr-login"
	return cred, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
