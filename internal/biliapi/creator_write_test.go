package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreatorArchivePartsEditDelete(t *testing.T) {
	var editQuery url.Values
	var editBody map[string]any
	var deleteForm url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/x2/creative/web/archives/sp", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"arc_audits":[{"Archive":{
				"aid":123,"bvid":"BV1aaaaaaaaa","tid":21,"title":"标题","state":0,"state_desc":"已通过",
				"duration":60,"tag":"标签1,标签2","desc":"简介","copyright":1,"no_reprint":1,
				"desc_format_id":9999,"dynamic":"动态","interactive":0,"no_public":0,"is_only_self":0,
				"cover":"https://i0.hdslb.com/cover.jpg","cover43":"","human_type2":1005,
				"recreate":-1,"is_dolby":0,"lossless_music":0
			},"stat":{"view":10,"like":2}}],"page":{"total":1}}}`)
	})
	mux.HandleFunc("/x/web/archive/videos", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("aid") != "123" {
			http.Error(w, "bad aid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"videos":[{"cid":555,"index":1,"title":"P1","duration":60}]}}`)
	})
	mux.HandleFunc("/x/vu/web/edit", func(w http.ResponseWriter, r *http.Request) {
		editQuery = r.URL.Query()
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &editBody)
		io.WriteString(w, `{"code":0,"data":{"aid":123,"bvid":"BV1aaaaaaaaa"}}`)
	})
	mux.HandleFunc("/x/web/archive/delete", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		deleteForm = r.PostForm
		io.WriteString(w, `{"code":0}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()

	archive, err := c.CreatorArchive(ctx, 123)
	if err != nil {
		t.Fatal(err)
	}
	if archive.Tag != "标签1,标签2" || archive.Copyright != 1 || archive.HumanType2 != 1005 {
		t.Fatalf("unexpected archive: %+v", archive)
	}
	parts, err := c.CreatorVideoParts(ctx, 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 || parts[0].CID != 555 {
		t.Fatalf("unexpected parts: %+v", parts)
	}

	aid, bvid, err := c.EditCreatorVideo(ctx, map[string]any{"aid": 123, "title": "新标题"})
	if err != nil {
		t.Fatal(err)
	}
	if aid != 123 || bvid != "BV1aaaaaaaaa" {
		t.Fatalf("unexpected edit result: %d %s", aid, bvid)
	}
	if editQuery.Get("csrf") != "jct" || editBody["csrf"] != "jct" || editBody["title"] != "新标题" {
		t.Fatalf("unexpected edit request: query=%v body=%v", editQuery, editBody)
	}
	if err := c.DeleteCreatorVideo(ctx, 123); err != nil {
		t.Fatal(err)
	}
	if deleteForm.Get("aid") != "123" || deleteForm.Get("csrf") != "jct" {
		t.Fatalf("unexpected delete form: %v", deleteForm)
	}
}

func TestUploadCreatorVideo(t *testing.T) {
	var (
		chunkPuts  int
		finishPart int
		addPayload map[string]any
		addQuery   url.Values
	)
	mux := http.NewServeMux()
	mux.HandleFunc("/preupload", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("name") != "file.mp4" || q.Get("size") != "12" || q.Get("r") != "upos" {
			http.Error(w, "bad preupload", http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, `{"OK":1,"auth":"auth-token","biz_id":555,"chunk_size":5,
			"endpoint":"http://%s","upos_uri":"upos://bucket/file.mp4","put_query":"os=upos"}`, r.Host)
	})
	mux.HandleFunc("/bucket/file.mp4", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.Method {
		case http.MethodPost:
			if _, ok := q["uploads"]; ok {
				io.WriteString(w, `{"OK":1,"bucket":"bucket","key":"file.mp4","upload_id":"u1"}`)
				return
			}
			var body struct {
				Parts []struct {
					PartNumber int    `json:"partNumber"`
					ETag       string `json:"eTag"`
				} `json:"parts"`
			}
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &body); err != nil {
				http.Error(w, "bad finish body", http.StatusBadRequest)
				return
			}
			finishPart = len(body.Parts)
			io.WriteString(w, `{"OK":1,"key":"file.mp4"}`)
		case http.MethodPut:
			chunkPuts++
			b, _ := io.ReadAll(r.Body)
			if q.Get("partNumber") == "" || q.Get("uploadId") != "u1" ||
				q.Get("chunks") != "3" || q.Get("total") != "12" ||
				int64(len(b)) != toInt(q.Get("size")) {
				http.Error(w, "bad chunk query", http.StatusBadRequest)
				return
			}
			io.WriteString(w, "MULTIPART_PUT_SUCCESS")
		default:
			http.Error(w, "bad method", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/x/vu/web/add/v3", func(w http.ResponseWriter, r *http.Request) {
		addQuery = r.URL.Query()
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &addPayload)
		io.WriteString(w, `{"code":0,"data":{"aid":999,"bvid":"BV1zzzzzzzzz"}}`)
	})
	c := newTestClient(t, mux, nil)

	dir := t.TempDir()
	path := filepath.Join(dir, "file.mp4")
	if err := os.WriteFile(path, []byte("hello world!"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stages []string
	result, err := c.UploadCreatorVideo(context.Background(), CreatorUploadOptions{
		FilePath: path, Title: "测试投稿", Desc: "简介", Tag: "测试,Go", TID: 21,
		Copyright: 1, NoReprint: 1,
		OnProgress: func(stage string, current, total int64) {
			stages = append(stages, stage)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.AID != 999 || result.BVID != "BV1zzzzzzzzz" || result.Filename != "file" {
		t.Fatalf("unexpected upload result: %+v", result)
	}
	if chunkPuts != 3 || finishPart != 3 {
		t.Fatalf("chunk puts = %d, finish parts = %d", chunkPuts, finishPart)
	}
	if addQuery.Get("csrf") != "jct" || addPayload["title"] != "测试投稿" ||
		addPayload["tag"] != "测试,Go" || addPayload["tid"].(float64) != 21 {
		t.Fatalf("unexpected add payload: query=%v body=%v", addQuery, addPayload)
	}
	videos := addPayload["videos"].([]any)
	video := videos[0].(map[string]any)
	if video["filename"] != "file" || video["cid"].(float64) != 555 {
		t.Fatalf("unexpected videos payload: %v", video)
	}
	joined := strings.Join(stages, ",")
	if !strings.Contains(joined, "preupload") || !strings.Contains(joined, "upload") ||
		!strings.Contains(joined, "finish") || !strings.Contains(joined, "submit") {
		t.Fatalf("unexpected progress stages: %v", stages)
	}
}

func toInt(s string) int64 {
	var n int64
	fmt.Sscanf(s, "%d", &n)
	return n
}
