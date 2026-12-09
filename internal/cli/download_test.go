package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jedib0t/go-pretty/v6/text"
)

func downloadTestMux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		bvid := r.URL.Query().Get("bvid")
		if bvid == "" {
			bvid = "BV1GJ411x7h7"
		}
		fmt.Fprintf(w, `{"code":0,"data":{"bvid":%q,"aid":123,"cid":456,"title":"测试视频","pubdate":1700000000,
			"duration":60,"pic":"http://%s/cover.jpg","owner":{"mid":7,"name":"测试UP"},"stat":{"view":1},
			"pages":[{"cid":456,"page":1,"part":"P1","duration":60}]}}`, bvid, r.Host)
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		bvid := r.URL.Query().Get("bvid")
		fmt.Fprintf(w, `{"code":0,"data":{"durl":[{"url":"http://%s/file/%s.mp4"}]}}`, r.Host, bvid)
	})
	mux.HandleFunc("/file/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fake-video-bytes")
	})
	mux.HandleFunc("/cover.jpg", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fake-cover-bytes")
	})
	return mux
}

func TestCLIDownloadVideoAndIncremental(t *testing.T) {
	mux := downloadTestMux(t)
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 1 || len(data["failed"].([]any)) != 0 {
		t.Fatalf("unexpected download summary: %+v", data)
	}
	files, err := filepath.Glob(filepath.Join(root, "up", "*", "*.mp4"))
	if err != nil || len(files) != 1 {
		t.Fatalf("files = %v, err=%v", files, err)
	}
	if st, err := os.Stat(files[0]); err != nil || st.Size() == 0 {
		t.Fatalf("bad file: %v", err)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 0 || data["skipped"].(float64) != 1 {
		t.Fatalf("incremental skip failed: %+v", data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--force")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if len(env.Data.(map[string]any)["downloaded"].([]any)) != 1 {
		t.Fatalf("force download failed: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7",
		"-o", root, "--since", "2030-01-01", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["dry_run"] != true || data["selected"].(float64) != 0 {
		t.Fatalf("unexpected dry-run: %+v", data)
	}
}

func TestCLIDownloadFavoritesIncremental(t *testing.T) {
	mux := downloadTestMux(t)
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"id":1,"fid":1,"mid":42,"attr":0,"title":"测试收藏",
			"media_count":2,"upper":{"name":"我"}}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/list", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"has_more":false,"medias":[
			{"id":1,"bvid":"BV1aaaaaaaaa","title":"A","duration":60,"pubtime":1700000000,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":1}},
			{"id":2,"bvid":"BV1bbbbbbbbb","title":"B","duration":61,"pubtime":1700000001,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":2}}
		]}}`)
	})
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "favorites", "1", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 2 || data["selected"].(float64) != 2 {
		t.Fatalf("unexpected favorites download: %+v", data)
	}
	files, _ := filepath.Glob(filepath.Join(root, "favorites", "*", "*.mp4"))
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "favorites", "1", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 0 || data["skipped"].(float64) != 2 {
		t.Fatalf("favorites incremental skip failed: %+v", data)
	}
}

func TestCLIDownloadGlobalStateFile(t *testing.T) {
	mux := downloadTestMux(t)
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"id":1,"fid":1,"mid":42,"attr":0,"title":"测试收藏",
			"media_count":1,"upper":{"name":"我"}}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/list", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"has_more":false,"medias":[
			{"id":1,"bvid":"BV1aaaaaaaaa","title":"A","duration":60,"pubtime":1700000000,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":1}}
		]}}`)
	})
	root := t.TempDir()
	if _, _, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := runCLIWithCred(t, mux, "--json", "download", "favorites", "1", "-o", root); err != nil {
		t.Fatal(err)
	}
	state := loadDownloadState(root)
	for _, key := range []string{"up/测试UP (7)", "favorites/测试收藏 (1)"} {
		if state.Sources[key] == nil || len(state.Sources[key].Completed) == 0 {
			t.Fatalf("missing source %q in global state: %+v", key, state.Sources)
		}
	}
	for _, legacy := range []string{
		filepath.Join(root, "up", "测试UP (7)", downloadStateFileName),
		filepath.Join(root, "favorites", "测试收藏 (1)", downloadStateFileName),
	} {
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Fatalf("legacy state should be removed: %s", legacy)
		}
	}
	if _, err := os.Stat(stateFilePath(root)); err != nil {
		t.Fatalf("global state missing: %v", err)
	}
}

func TestCLIDownloadMigratesLegacyState(t *testing.T) {
	mux := downloadTestMux(t)
	root := t.TempDir()
	sourceDir := filepath.Join(root, "up", "测试UP (7)")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const filename = "测试视频 [BV1GJ411x7h7].mp4"
	if err := os.WriteFile(filepath.Join(sourceDir, filename), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := `{"version":1,"completed":{"BV1GJ411x7h7":"` + filename + `"}}`
	if err := os.WriteFile(stateFilePath(sourceDir), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["skipped"].(float64) != 1 || len(data["downloaded"].([]any)) != 0 {
		t.Fatalf("legacy state was not used: %+v", data)
	}
	if _, err := os.Stat(stateFilePath(sourceDir)); !os.IsNotExist(err) {
		t.Fatalf("legacy state file should be removed: %v", err)
	}
	state := loadDownloadState(root)
	src := state.Sources["up/测试UP (7)"]
	if src == nil || src.Completed["BV1GJ411x7h7"] != filename {
		t.Fatalf("legacy state was not merged: %+v", state.Sources)
	}
}

func TestDownloadFilterAndRate(t *testing.T) {
	f, err := newDownloadFilter(&downloadOptions{
		since: "2024-01-01", until: "2024-01-31", include: "(?i)go", exclude: "旧", max: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	items := []downloadItem{
		{BVID: "BV1aaaaaaaaa", Title: "Go 教程", PubTime: time.Date(2024, 1, 10, 0, 0, 0, 0, time.Local).Unix()},
		{BVID: "BV1bbbbbbbbb", Title: "Go 旧版", PubTime: time.Date(2024, 1, 11, 0, 0, 0, 0, time.Local).Unix()},
		{BVID: "BV1ccccccccc", Title: "Go 进阶", PubTime: time.Date(2024, 1, 12, 0, 0, 0, 0, time.Local).Unix()},
		{BVID: "BV1ddddddddd", Title: "Go 超出", PubTime: time.Date(2024, 1, 13, 0, 0, 0, 0, time.Local).Unix()},
		{BVID: "BV1eeeeeeeee", Title: "Python", PubTime: time.Date(2024, 1, 14, 0, 0, 0, 0, time.Local).Unix()},
		{BVID: "BV1fffffffff", Title: "Go 太早", PubTime: time.Date(2023, 12, 31, 0, 0, 0, 0, time.Local).Unix()},
	}
	got := f.apply(items)
	if len(got) != 2 || got[0].BVID != "BV1aaaaaaaaa" || got[1].BVID != "BV1ccccccccc" {
		t.Fatalf("unexpected filter result: %+v", got)
	}
	for raw, want := range map[string]int64{"0": 0, "500K": 512000, "2M": 2 * 1024 * 1024, "1.5M": 1572864, "3MB/s": 3 * 1024 * 1024} {
		got, err := parseRateLimit(raw)
		if err != nil || got != want {
			t.Fatalf("parseRateLimit(%q) = %d, %v", raw, got, err)
		}
	}
	if _, err := parseRateLimit("abc"); err == nil {
		t.Fatal("expected invalid rate error")
	}
}

func TestDownloadDurationFilter(t *testing.T) {
	for raw, want := range map[string]time.Duration{
		"10m":     10 * time.Minute,
		"10min":   10 * time.Minute,
		"90s":     90 * time.Second,
		"1h30m":   90 * time.Minute,
		"1h30min": 90 * time.Minute,
		"1 hour":  time.Hour,
		"1.5m":    90 * time.Second,
		"1m30sec": 90 * time.Second,
		"0":       0,
	} {
		got, err := parseDurationFilter("--max-duration", raw)
		if err != nil || got != want {
			t.Fatalf("parseDurationFilter(%q) = %v, %v", raw, got, err)
		}
	}
	if _, err := parseDurationFilter("--max-duration", "10"); err == nil {
		t.Fatal("expected missing-unit error")
	}
	if _, err := newDownloadFilter(&downloadOptions{minDuration: "10m", maxDuration: "5m"}); err == nil {
		t.Fatal("expected min > max error")
	}

	f, err := newDownloadFilter(&downloadOptions{minDuration: "5m", maxDuration: "10min"})
	if err != nil {
		t.Fatal(err)
	}
	items := []downloadItem{
		{BVID: "BV1short0000", Title: "太短", Duration: 299},
		{BVID: "BV1min000000", Title: "刚好五分钟", Duration: 300},
		{BVID: "BV1max000000", Title: "刚好十分钟", Duration: 600},
		{BVID: "BV1long00000", Title: "太长", Duration: 601},
		{BVID: "BV1unknown00", Title: "时长未知", Duration: 0},
	}
	got := f.apply(items)
	if len(got) != 2 || got[0].BVID != "BV1min000000" || got[1].BVID != "BV1max000000" {
		t.Fatalf("unexpected duration filter result: %+v", got)
	}
}

func TestCLIDownloadDurationFilter(t *testing.T) {
	mux := downloadTestMux(t)
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7",
		"-o", root, "--max-duration", "30s", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["selected"].(float64) != 0 || len(data["items"].([]any)) != 0 {
		t.Fatalf("long video should be filtered: %+v", data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7",
		"-o", t.TempDir(), "--max-duration", "2min", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["selected"].(float64) != 1 || len(data["items"].([]any)) != 1 {
		t.Fatalf("short video should pass: %+v", data)
	}
}

func TestCLIDownloadMultiPart(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"bvid":"BV1GJ411x7h7","aid":123,"cid":456,"title":"多P视频","pubdate":1700000000,
			"duration":120,"pic":"http://%s/cover.jpg","owner":{"mid":7,"name":"测试UP"},"stat":{"view":1},
			"pages":[{"cid":456,"page":1,"part":"P1","duration":60},{"cid":457,"page":2,"part":"P2","duration":60}]}}`, r.Host)
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		cid := r.URL.Query().Get("cid")
		fmt.Fprintf(w, `{"code":0,"data":{"durl":[{"url":"http://%s/file/%s.mp4"}]}}`, r.Host, cid)
	})
	mux.HandleFunc("/file/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fake")
	})
	mux.HandleFunc("/cover.jpg", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fake-cover")
	})
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--cover")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 2 || len(data["covers"].([]any)) != 1 {
		t.Fatalf("unexpected multipart download: %+v", env.Data)
	}
	folder := filepath.Join(root, "up", "测试UP (7)", "多P视频 [BV1GJ411x7h7]")
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".mp4") {
			files = append(files, e.Name())
		}
	}
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	for _, want := range []string{"P1 ", "P2 "} {
		found := false
		for _, file := range files {
			if strings.HasPrefix(file, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing %s part in %v", want, files)
		}
	}
	covers := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(strings.ToLower(e.Name()), "cover.") {
			covers++
		}
	}
	if covers != 1 {
		t.Fatalf("cover files = %d", covers)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--cover")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["skipped"].(float64) != 2 {
		t.Fatalf("multipart incremental skip failed: %+v", env.Data)
	}

	// Without the state file the folder layout must still be detected by
	// scanning file names, including the cover inside the video folder.
	if err := os.Remove(stateFilePath(root)); err != nil {
		t.Fatal(err)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--cover")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 0 || len(data["covers"].([]any)) != 0 ||
		data["skipped"].(float64) != 2 {
		t.Fatalf("folder layout scan failed: %+v", data)
	}
}

func TestCLIDownloadMultiPartLegacyFlatLayout(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"bvid":"BV1GJ411x7h7","aid":123,"cid":456,"title":"多P视频","pubdate":1700000000,
			"duration":120,"owner":{"mid":7,"name":"测试UP"},"stat":{"view":1},
			"pages":[{"cid":456,"page":1,"part":"P1","duration":60},{"cid":457,"page":2,"part":"P2","duration":60}]}}`)
	})
	root := t.TempDir()
	sourceDir := filepath.Join(root, "up", "测试UP (7)")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"多P视频 [BV1GJ411x7h7].mp4",
		"多P视频 - P2 P2 [BV1GJ411x7h7].mp4",
	} {
		if err := os.WriteFile(filepath.Join(sourceDir, name), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["downloaded"].([]any)) != 0 || data["skipped"].(float64) != 2 {
		t.Fatalf("legacy flat layout was not skipped: %+v", data)
	}
	if _, err := os.Stat(filepath.Join(sourceDir, "多P视频 [BV1GJ411x7h7]")); !os.IsNotExist(err) {
		t.Fatalf("legacy layout must not create an empty folder: %v", err)
	}
}

func TestCLIDownloadSkipsPaywalledVideo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"bvid":"BV1GJ411x7h7","aid":123,"cid":456,"title":"付费视频","pubdate":1700000000,
			"duration":60,"owner":{"mid":7,"name":"测试UP"},"stat":{"view":1},
			"pages":[{"cid":456,"page":1,"part":"P1","duration":60}]}}`)
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"is_preview":1,"dash":{"duration":10,
			"video":[{"id":80,"baseUrl":"http://cdn.invalid/preview.m4s","bandwidth":1000}],
			"audio":[{"id":30280,"baseUrl":"http://cdn.invalid/a.m4s","bandwidth":192}]}}}`)
	})
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root)
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["unavailable"].([]any)) != 1 || len(data["failed"].([]any)) != 0 ||
		len(data["downloaded"].([]any)) != 0 {
		t.Fatalf("paywalled video should be skipped: %+v", data)
	}
}

func TestFFmpegMissing(t *testing.T) {
	t.Setenv("PATH", "")
	r := &downloadRunner{a: &App{Err: &bytes.Buffer{}}}
	if _, err := r.ffmpegPath(); err == nil {
		t.Fatal("expected ffmpeg detection error")
	}
}

func TestCLIDownloadCover(t *testing.T) {
	mux := downloadTestMux(t)
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--cover")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if len(data["covers"].([]any)) != 1 {
		t.Fatalf("unexpected cover summary: %+v", data)
	}
	covers, _ := filepath.Glob(filepath.Join(root, "up", "*", "*.cover.jpg"))
	if len(covers) != 1 {
		t.Fatalf("cover files = %v", covers)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7", "-o", root, "--cover")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if len(data["covers"].([]any)) != 0 || data["skipped"].(float64) != 1 {
		t.Fatalf("cover incremental failed: %+v", data)
	}

	// A completed video plus its cover must be pre-skipped on the next run;
	// the bvid#cover state key must not be mistaken for a multi-P part.
	_, out, _, err = runCLIWithCred(t, mux, "--json", "download", "video", "BV1GJ411x7h7",
		"-o", root, "--cover", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["skipped"].(float64) != 1 || len(data["items"].([]any)) != 0 {
		t.Fatalf("covered video was not pre-skipped: %+v", data)
	}
}

func TestCLIDownloadDryRunHumanTableStaysCompact(t *testing.T) {
	t.Setenv("OUTPUT", "rich")
	mux := downloadTestMux(t)
	root := t.TempDir()
	_, out, _, err := runCLIWithCred(t, mux, "download", "video", "BV1GJ411x7h7",
		"-o", root, "--cover", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	rendered := out.String()
	if !strings.Contains(rendered, "发布日期") || !strings.Contains(rendered, "封面") ||
		!strings.Contains(rendered, "输出目录") {
		t.Fatalf("missing dry-run columns:\n%s", rendered)
	}
	if strings.Contains(rendered, "目标路径") {
		t.Fatalf("full target path column should not be rendered:\n%s", rendered)
	}
	// A box border after the title shifts when the terminal renders
	// ambiguous-width kaomoji glyphs differently from go-pretty.
	if strings.ContainsAny(rendered, "┌├│└") {
		t.Fatalf("dry-run table must stay borderless:\n%s", rendered)
	}
	lines := strings.Split(rendered, "\n")
	headerAt := -1
	for i, line := range lines {
		if strings.Contains(line, "BV号") && strings.Contains(line, "标题") {
			headerAt = i
			if strings.Index(line, "BV号") > strings.Index(line, "标题") {
				t.Fatalf("title must be the last column:\n%s", line)
			}
			break
		}
	}
	if headerAt < 0 {
		t.Fatalf("missing table header:\n%s", rendered)
	}
	for _, line := range lines[headerAt:] {
		if width := text.StringWidth(line); width > 100 {
			t.Fatalf("dry-run line is %d columns wide (want <= 100): %q", width, line)
		}
	}
}

func TestCLIDownloadShowsBatchProgress(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"id":1,"fid":1,"mid":42,"attr":0,"title":"测试收藏",
			"media_count":3,"upper":{"name":"我"}}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/list", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"has_more":false,"medias":[
			{"id":1,"bvid":"BV1aaaaaaaaa","title":"A","duration":60,"pubtime":1700000000,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":1}},
			{"id":2,"bvid":"BV1bbbbbbbbb","title":"B","duration":61,"pubtime":1700000001,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":2}},
			{"id":3,"bvid":"BV1ccccccccc","title":"C","duration":62,"pubtime":1700000002,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":3}}
		]}}`)
	})
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"bvid":%q,"aid":123,"cid":456,"title":"测试视频","pubdate":1700000000,
			"duration":60,"owner":{"mid":7,"name":"测试UP"},"stat":{"view":1},
			"pages":[{"cid":456,"page":1,"part":"P1","duration":60}]}}`, r.URL.Query().Get("bvid"))
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"code":0,"data":{"durl":[{"url":"http://%s/file/%s.mp4"}]}}`, r.Host, r.URL.Query().Get("bvid"))
	})
	mux.HandleFunc("/file/", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fake-video-bytes")
	})
	root := t.TempDir()
	_, out, errOut, err := runCLIWithCred(t, mux, "download", "favorites", "1", "-o", root)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut.String())
	}
	progress := errOut.String()
	for _, want := range []string{
		"待下载 3 个",
		"[1/3] ▶ BV1aaaaaaaaa",
		"[2/3] ▶ BV1bbbbbbbbb",
		"[3/3] ▶ BV1ccccccccc",
		"  [1/3] 下载视频...",
		"  [3/3] 下载视频...",
		"  [2/3] 完成视频: ",
	} {
		if !strings.Contains(progress, want) {
			t.Fatalf("progress output missing %q:\n%s", want, progress)
		}
	}
	// The batch counter must follow the download order, not repeat the last one.
	if strings.Index(progress, "[1/3] ▶") > strings.Index(progress, "[3/3] ▶") {
		t.Fatalf("batch markers out of order:\n%s", progress)
	}
	if files, _ := filepath.Glob(filepath.Join(root, "favorites", "*", "*.mp4")); len(files) != 3 {
		t.Fatalf("files = %v", files)
	}
	_ = out
}

func TestDownloadRunnerProgressPrefix(t *testing.T) {
	r := &downloadRunner{a: &App{Err: &bytes.Buffer{}}}
	if got := r.progressPrefix(); got != "" {
		t.Fatalf("single video prefix = %q", got)
	}
	r.setBatch(2, 5)
	if got := r.progressPrefix(); got != "[2/5] " {
		t.Fatalf("batch prefix = %q", got)
	}
	r.partTotal, r.partIndex = 3, 1
	if got := r.progressPrefix(); got != "[2/5] P1/3 " {
		t.Fatalf("part prefix = %q", got)
	}
	// A single-P video never shows a part counter.
	r.setBatch(1, 1)
	if got := r.progressPrefix(); got != "P1/3 " {
		t.Fatalf("part only prefix = %q", got)
	}
	r.partTotal, r.partIndex = 0, 0
	if got := r.progressPrefix(); got != "" {
		t.Fatalf("reset prefix = %q", got)
	}
}
