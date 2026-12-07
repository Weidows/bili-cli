package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/weidows/bili-cli/internal/auth"
)

const (
	itImgKey = "7cd084941338484aae1ad9425b84077c"
	itSubKey = "4932caff0ff746eab6f01bf08b70ac45"
)

func navHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, `{"code":-101,"message":"账号未登录","data":{"isLogin":false,"wbi_img":{`+
		`"img_url":"https://i0.hdslb.com/bfs/wbi/%s.png","sub_url":"https://i0.hdslb.com/bfs/wbi/%s.png"}}}`,
		itImgKey, itSubKey)
}

func videoHandler(w http.ResponseWriter, r *http.Request) {
	bvid := r.URL.Query().Get("bvid")
	if bvid == "BV1missing00" {
		io.WriteString(w, `{"code":-404,"message":"啥都木有"}`)
		return
	}
	fmt.Fprintf(w, `{"code":0,"data":{`+
		`"bvid":%q,"aid":"123","cid":"456","title":"测试视频","desc":"简介","duration":83,`+
		`"owner":{"mid":7,"name":"测试UP"},"stat":{"view":10000,"danmaku":1,"like":2,"coin":3,"favorite":4,"share":5},`+
		`"pages":[{"cid":456,"page":1,"part":"P1","duration":83}]}}`, bvid)
}

func runCLI(t *testing.T, handler http.Handler, args ...string) (*App, *bytes.Buffer, *bytes.Buffer, error) {
	t.Helper()
	return runCLIWithCredential(t, handler, false, args...)
}

func runCLIWithCred(t *testing.T, handler http.Handler, args ...string) (*App, *bytes.Buffer, *bytes.Buffer, error) {
	t.Helper()
	return runCLIWithCredential(t, handler, true, args...)
}

func runCLIWithCredential(t *testing.T, handler http.Handler, withCred bool, args ...string) (*App, *bytes.Buffer, *bytes.Buffer, error) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	cfg := t.TempDir()
	// pflag resets App.ConfigDir to its default when the flag is registered, so
	// drive the store through the environment instead.
	t.Setenv(auth.ConfigDirEnv, cfg)
	a := &App{
		Out:         out,
		Err:         errOut,
		In:          strings.NewReader(""),
		Timeout:     5 * time.Second,
		apiBase:     srv.URL,
		vcBase:      srv.URL,
		memberBase:  srv.URL,
		commentBase: srv.URL,
	}
	store := &auth.Store{Dir: cfg}
	if err := store.SaveDevice(&auth.Device{Buvid3: "b3", Buvid4: "b4", BNut: "1"}); err != nil {
		t.Fatal(err)
	}
	if withCred {
		if err := store.Save(&auth.Credential{
			SessData: "sess", BiliJCT: "jct", DedeUserID: "42",
		}); err != nil {
			t.Fatal(err)
		}
	}
	root := newRootCommand(a)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	if err != nil {
		a.emitError(err)
	}
	return a, out, errOut, err
}

func decodeEnvelope(t *testing.T, b []byte) Envelope {
	t.Helper()
	var env Envelope
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("invalid JSON envelope: %v\n%s", err, b)
	}
	return env
}

func TestCLIVideoJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", videoHandler)
	_, out, _, err := runCLI(t, mux, "--json", "video", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if !env.OK {
		t.Fatalf("expected ok, got %+v", env.Error)
	}
	data, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("unexpected data type %T", env.Data)
	}
	video := data["video"].(map[string]any)
	if video["bvid"] != "BV1GJ411x7h7" || video["duration"] != "01:23" {
		t.Fatalf("unexpected video payload: %+v", video)
	}
	if video["aid"].(float64) != 123 {
		t.Fatalf("aid not normalized: %+v", video["aid"])
	}
}

func TestCLIHotJSON(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/popular", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"list":[`+
			`{"bvid":"BV1aaaaaaaaa","aid":1,"title":"A","duration":60,"owner":{"mid":1,"name":"u1"},"stat":{"view":10,"like":2}},`+
			`{"bvid":"BV1bbbbbbbbb","aid":2,"title":"B","duration":61,"owner":{"mid":2,"name":"u2"},"stat":{"view":20,"like":3}}`+
			`]}}`)
	})
	_, out, _, err := runCLI(t, mux, "--json", "hot", "--max", "2")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	items := data["items"].([]any)
	if len(items) != 2 || data["count"].(float64) != 2 {
		t.Fatalf("unexpected hot payload: %+v", data)
	}
}

func TestCLIErrorEnvelope(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", videoHandler)
	_, out, _, err := runCLI(t, mux, "--json", "video", "BV1missing00")
	if err == nil {
		t.Fatal("expected an error")
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.OK || env.Error == nil || env.Error.Code != "not_found" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}

func TestCLIStatusNotAuthenticated(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	_, out, _, err := runCLI(t, mux, "--json", "--no-browser", "status")
	if err == nil {
		t.Fatal("expected not_authenticated")
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Error == nil || env.Error.Code != "not_authenticated" {
		t.Fatalf("unexpected status envelope: %+v", env)
	}
}

func TestCLIHumanOutput(t *testing.T) {
	t.Setenv("OUTPUT", "rich")
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", videoHandler)
	_, out, _, err := runCLI(t, mux, "video", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "测试视频") || !strings.Contains(text, "01:23") {
		t.Fatalf("unexpected human output:\n%s", text)
	}
}

func TestCLIUserVideosFallback(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/space/wbi/arc/search", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPreconditionFailed)
	})
	mux.HandleFunc("/x/series/recArchivesByKeywords", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"archives":[`+
			`{"aid":99,"bvid":"BV1ccccccccc","title":"回退视频","duration":1170,"stat":{"view":42}}`+
			`],"page":{"total":1}}}`)
	})
	mux.HandleFunc("/x/space/wbi/acc/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":-352,"message":"风控校验失败"}`)
	})
	mux.HandleFunc("/x/web-interface/card", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"card":{"mid":946974,"name":"测试UP","sign":"签名",`+
			`"level_info":{"current_level":6},"vip":{"type":2,"status":1}},"follower":100,"archive_count":1}}`)
	})
	_, out, _, err := runCLI(t, mux, "--json", "user-videos", "946974", "--max", "1")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	items := env.Data.([]any)
	if len(items) != 1 {
		t.Fatalf("unexpected items: %+v", items)
	}
	video := items[0].(map[string]any)
	if video["aid"].(float64) != 99 || video["duration"] != "19:30" {
		t.Fatalf("unexpected fallback video: %+v", video)
	}
	owner := video["owner"].(map[string]any)
	if owner["name"] != "测试UP" {
		t.Fatalf("fallback author not filled: %+v", owner)
	}
}
