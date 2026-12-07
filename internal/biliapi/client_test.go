package biliapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/weidows/bili-cli/internal/auth"
)

const (
	testImgKey = "7cd084941338484aae1ad9425b84077c"
	testSubKey = "4932caff0ff746eab6f01bf08b70ac45"
)

func testNavPayload() string {
	return `{"code":-101,"message":"账号未登录","data":{"isLogin":false,"wbi_img":{` +
		`"img_url":"https://i0.hdslb.com/bfs/wbi/` + testImgKey + `.png",` +
		`"sub_url":"https://i0.hdslb.com/bfs/wbi/` + testSubKey + `.png"}}}`
}

func newTestClient(t *testing.T, handler http.Handler, mutate func(*Options)) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	opts := Options{
		BaseURL:    srv.URL,
		VCURL:      srv.URL,
		MemberURL:  srv.URL,
		CommentURL: srv.URL,
		Device:     &auth.Device{Buvid3: "dev3", Buvid4: "dev4", BNut: "123"},
		Credential: &auth.Credential{SessData: "sess", BiliJCT: "jct", DedeUserID: "42"},
		Retries:    -1,
	}
	if mutate != nil {
		mutate(&opts)
	}
	return New(opts)
}

func wridFromQuery(query string) string {
	for _, part := range strings.Split(query, "&") {
		k, v, ok := strings.Cut(part, "=")
		if ok && k == "w_rid" {
			return v
		}
	}
	return ""
}

func TestGetWBI_SignsAndSendsCookies(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/wbi", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		wts, err := strconv.ParseInt(q.Get("wts"), 10, 64)
		if err != nil {
			http.Error(w, "missing wts", http.StatusBadRequest)
			return
		}
		params := map[string]string{}
		for k, vs := range q {
			if k == "w_rid" || len(vs) == 0 {
				continue
			}
			params[k] = vs[0]
		}
		signed, err := SignParams(params, testImgKey, testSubKey, wts)
		if err != nil || wridFromQuery(signed) != q.Get("w_rid") {
			http.Error(w, "bad signature", http.StatusBadRequest)
			return
		}
		cookie := r.Header.Get("Cookie")
		for _, want := range []string{
			"SESSDATA=sess", "bili_" + "jct=jct", "DedeUserID=42",
			"buvid3=dev3", "buvid4=dev4", "b_nut=123",
		} {
			if !strings.Contains(cookie, want) {
				http.Error(w, "missing cookie "+want, http.StatusBadRequest)
				return
			}
		}
		fmt.Fprint(w, `{"code":0,"data":{"ok":true}}`)
	})

	c := newTestClient(t, mux, nil)
	data, err := c.GetWBI(context.Background(), "/wbi", map[string]string{"mid": "42", "keyword": "五 一"})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("unexpected data: %s", data)
	}
}

func TestNav_LoggedOutIsNotAnError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	c := newTestClient(t, mux, nil)
	nav, err := c.Nav(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if nav.IsLogin || nav.Mid != 0 {
		t.Fatalf("unexpected nav: %+v", nav)
	}
}

func TestErrorMapping(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/err", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":-101,"message":"账号未登录"}`)
	})
	mux.HandleFunc("/http412", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPreconditionFailed)
	})
	mux.HandleFunc("/bad", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html>blocked</html>`)
	})
	c := newTestClient(t, mux, nil)

	_, err := c.Get(context.Background(), "/err", nil)
	if !IsKind(err, KindNotAuthenticated) {
		t.Fatalf("expected not_authenticated, got %v (%v)", err, KindOf(err))
	}
	_, err = c.Get(context.Background(), "/http412", nil)
	if !IsKind(err, KindRateLimited) {
		t.Fatalf("expected rate_limited, got %v (%v)", err, KindOf(err))
	}
	_, err = c.Get(context.Background(), "/bad", nil)
	if !IsKind(err, KindUpstream) {
		t.Fatalf("expected upstream_error, got %v (%v)", err, KindOf(err))
	}
}

func TestWBI_RefreshesKeysOnRiskControl(t *testing.T) {
	var navCalls, riskCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&navCalls, 1)
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/risk", func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&riskCalls, 1) == 1 {
			io.WriteString(w, `{"code":-352,"message":"风控校验失败"}`)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"ok":true}}`)
	})
	c := newTestClient(t, mux, nil)
	if _, err := c.GetWBI(context.Background(), "/risk", map[string]string{"x": "1"}); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&navCalls); got != 2 {
		t.Fatalf("nav calls = %d, want 2 (initial + refresh)", got)
	}
	if got := atomic.LoadInt32(&riskCalls); got != 2 {
		t.Fatalf("risk calls = %d, want 2", got)
	}
}

func TestPostIsNotRetried(t *testing.T) {
	var calls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/write", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	})
	c := newTestClient(t, mux, func(o *Options) { o.Retries = 3 })
	_, err := c.PostForm(context.Background(), "/write", map[string]string{"csrf": "x"}, requestMeta{})
	if err == nil {
		t.Fatal("expected error")
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("write request attempted %d times, want 1", got)
	}
}

func TestEncodeForm(t *testing.T) {
	form := url.Values{}
	form.Set("b", "2")
	form.Set("a", "1 2")
	if got, want := encodeForm(map[string]string{"b": "2", "a": "1 2"}), "a=1%202&b=2"; got != want {
		t.Fatalf("encodeForm = %q, want %q", got, want)
	}
}

func TestNavParsesMixedNumericTypes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"isLogin":true,"mid":"38283369","uname":"u","coins":12.5,"money":774.1,
			"vipStatus":1,"vipType":2,"following":377,"fans":187,
			"level_info":{"current_level":6}}}`)
	})
	c := newTestClient(t, mux, nil)
	nav, err := c.Nav(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !nav.IsLogin || nav.Mid != 38283369 || nav.Level != 6 || nav.Coins != 12 ||
		nav.Money != 774 || nav.VipType != 2 || nav.VipStatus != 1 ||
		nav.Following != 377 || nav.Follower != 187 {
		t.Fatalf("unexpected nav: %+v", nav)
	}
}
