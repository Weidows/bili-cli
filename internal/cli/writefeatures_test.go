package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIFavoriteFolderCRUD(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/v3/fav/folder/add", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"id":123}}`)
	})
	mux.HandleFunc("/x/v3/fav/folder/edit", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/folder/del", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"id":123,"fid":1,"mid":42,"attr":0,"title":"旧名",
			"intro":"旧简介","cover":"c","media_count":1,"upper":{"name":"我"}}}`)
	})

	_, out, _, err := runCLIWithCred(t, mux, "--json", "favorites", "create", "收藏", "--private")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "favorite_folder_create" || data["folder_id"].(float64) != 123 {
		t.Fatalf("unexpected create payload: %+v", data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "edit", "123", "--title", "新名", "--public")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["action"] != "favorite_folder_edit" || data["title"] != "新名" || data["private"].(bool) {
		t.Fatalf("unexpected edit payload: %+v", data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "delete", "123", "456", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_folder_delete" {
		t.Fatalf("unexpected delete payload: %+v", env.Data)
	}
}

func TestCLIPrivateMessagesAndSystem(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/session_svr/v1/session_svr/get_sessions", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("session_type") == "7" {
			io.WriteString(w, `{"code":0,"data":{"has_more":0,"session_list":[
				{"talker_id":900,"session_type":1,"system_msg_type":5,"group_name":"系统通知",
				 "unread_count":1,"session_ts":1700000000000000,
				 "last_msg":{"sender_uid":900,"msg_type":10,"content":"{\"title\":\"通知\",\"text\":\"内容\"}","timestamp":1700000000}}
			]}}`)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"has_more":0,"session_list":[
			{"talker_id":7,"session_type":1,"unread_count":2,"session_ts":1700000000000000,
			 "last_msg":{"sender_uid":7,"msg_type":1,"content":"{\"content\":\"hi\"}","timestamp":1700000000}}
		]}}`)
	})
	mux.HandleFunc("/account/v1/user/cards", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":[{"mid":7,"name":"alice"},{"mid":900,"name":"系统通知"}]}`)
	})
	mux.HandleFunc("/svr_sync/v1/svr_sync/fetch_session_msgs", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"has_more":0,"messages":[
			{"sender_uid":42,"receiver_id":7,"msg_type":1,"content":"{\"content\":\"me\"}","msg_seqno":2,"timestamp":1700000002},
			{"sender_uid":7,"receiver_id":42,"msg_type":1,"content":"{\"content\":\"hi\"}","msg_seqno":1,"timestamp":1700000001}
		]}}`)
	})
	mux.HandleFunc("/web_im/v1/web_im/send_msg", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"msg_key":123}}`)
	})

	_, out, _, err := runCLIWithCred(t, mux, "--json", "pm", "--max", "5")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if len(env.Data.(map[string]any)["sessions"].([]any)) != 1 {
		t.Fatalf("unexpected pm payload: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "system", "--max", "5")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if len(env.Data.(map[string]any)["sessions"].([]any)) != 1 {
		t.Fatalf("unexpected system payload: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "pm", "7", "--max", "5")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if len(env.Data.(map[string]any)["messages"].([]any)) != 2 {
		t.Fatalf("unexpected pm history: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "pm", "send", "7", "hello")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "pm_send" {
		t.Fatalf("unexpected pm send: %+v", env.Data)
	}
}

func TestCLICreatorWrite(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x2/creative/web/archives/sp", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"arc_audits":[{"Archive":{
			"aid":123,"bvid":"BV1GJ411x7h7","tid":21,"title":"测试视频","tag":"标签","desc":"简介",
			"copyright":1,"no_reprint":1,"desc_format_id":9999,"cover":"https://i0.hdslb.com/cover.jpg",
			"human_type2":1005,"recreate":-1
		},"stat":{"view":1}}],"page":{"total":1}}}`)
	})
	mux.HandleFunc("/x/web/archive/videos", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"videos":[{"cid":456,"index":1,"title":"P1","duration":60}]}}`)
	})
	mux.HandleFunc("/x/vu/web/edit", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"aid":123,"bvid":"BV1GJ411x7h7"}}`)
	})
	mux.HandleFunc("/x/web/archive/delete", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})

	_, out, _, err := runCLIWithCred(t, mux, "--json", "creator-edit", "BV1GJ411x7h7", "--title", "新标题", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	payload := env.Data.(map[string]any)["payload"].(map[string]any)
	if payload["title"] != "新标题" || payload["aid"].(float64) != 123 {
		t.Fatalf("unexpected dry-run payload: %+v", payload)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "creator-edit", "BV1GJ411x7h7", "--title", "新标题")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "creator_edit" {
		t.Fatalf("unexpected edit payload: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "creator-delete", "BV1GJ411x7h7", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "creator_delete" {
		t.Fatalf("unexpected delete payload: %+v", env.Data)
	}
}

func TestCLICreatorUpload(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/preupload", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"OK":1,"auth":"auth","biz_id":555,"chunk_size":5,
			"endpoint":"http://%s","upos_uri":"upos://bucket/file.mp4"}`, r.Host)
	})
	mux.HandleFunc("/bucket/file.mp4", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			if _, ok := r.URL.Query()["uploads"]; ok {
				io.WriteString(w, `{"OK":1,"upload_id":"u1"}`)
			} else {
				io.WriteString(w, `{"OK":1}`)
			}
		case http.MethodPut:
			io.WriteString(w, "MULTIPART_PUT_SUCCESS")
		}
	})
	mux.HandleFunc("/x/vu/web/add/v3", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"aid":999,"bvid":"BV1zzzzzzzzz"}}`)
	})
	path := filepath.Join(t.TempDir(), "file.mp4")
	if err := os.WriteFile(path, []byte("hello world!"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, _, err := runCLIWithCred(t, mux, "--json", "creator-upload", path,
		"--title", "测试投稿", "--tag", "测试", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "creator_upload" || data["bvid"] != "BV1zzzzzzzzz" {
		t.Fatalf("unexpected upload payload: %+v", data)
	}
}
