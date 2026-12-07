package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	defaultExploreUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	warmupURL        = "https://www.bilibili.com/"
	fingerSPIURL     = "https://api.bilibili.com/x/frontend/finger/spi"
)

// Device holds the anonymous fingerprint cookies Bilibili uses for rate
// limiting. A stable buvid3 dramatically reduces -352/412 risk-control hits,
// so these are cached on disk and reused across runs.
type Device struct {
	Buvid3  string `json:"buvid3,omitempty"`
	Buvid4  string `json:"buvid4,omitempty"`
	BNut    string `json:"b_nut,omitempty"`
	SavedAt int64  `json:"saved_at,omitempty"`

	mu sync.Mutex
}

// Cookies returns the device cookies that should be sent with API requests.
func (d *Device) Cookies() [][2]string {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cookiesLocked()
}

func (d *Device) cookiesLocked() [][2]string {
	fields := [][2]string{
		{"buvid3", d.Buvid3},
		{"buvid4", d.Buvid4},
		{"b_nut", d.BNut},
	}
	out := make([][2]string, 0, len(fields))
	for _, f := range fields {
		if f[1] != "" {
			out = append(out, f)
		}
	}
	return out
}

// Ensure populates missing fingerprint cookies. It first visits the homepage
// (which is the most reliable way to obtain buvid3 + b_nut) and falls back to
// the finger/spi endpoint for buvid4.
func (d *Device) Ensure(ctx context.Context, hc *http.Client, ua string) error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Buvid3 != "" && d.Buvid4 != "" && d.BNut != "" {
		return nil
	}
	if ua == "" {
		ua = defaultExploreUA
	}

	// 1. Homepage warm-up: sets buvid3 and b_nut, occasionally buvid4.
	if d.Buvid3 == "" || d.BNut == "" || d.Buvid4 == "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, warmupURL, nil)
		if err == nil {
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
			req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
			if resp, err := hc.Do(req); err == nil {
				for _, ck := range resp.Cookies() {
					switch ck.Name {
					case "buvid3":
						if ck.Value != "" {
							d.Buvid3 = ck.Value
						}
					case "buvid4":
						if ck.Value != "" {
							d.Buvid4 = ck.Value
						}
					case "b_nut":
						if ck.Value != "" {
							d.BNut = ck.Value
						}
					}
				}
				io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
				resp.Body.Close()
			}
		}
	}

	// 2. finger/spi for buvid4 (and buvid3 as a last resort).
	if d.Buvid3 == "" || d.Buvid4 == "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fingerSPIURL, nil)
		if err == nil {
			req.Header.Set("User-Agent", ua)
			req.Header.Set("Referer", "https://www.bilibili.com/")
			if resp, err := hc.Do(req); err == nil {
				var payload struct {
					Code int `json:"code"`
					Data struct {
						B3 string `json:"b_3"`
						B4 string `json:"b_4"`
					} `json:"data"`
				}
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
				resp.Body.Close()
				if json.Unmarshal(body, &payload) == nil && payload.Code == 0 {
					if d.Buvid3 == "" && payload.Data.B3 != "" {
						d.Buvid3 = payload.Data.B3
					}
					if d.Buvid4 == "" && payload.Data.B4 != "" {
						d.Buvid4 = payload.Data.B4
					}
				}
			}
		}
	}

	if d.Buvid3 == "" {
		return fmt.Errorf("获取匿名指纹 buvid3 失败")
	}
	d.SavedAt = time.Now().Unix()
	return nil
}
