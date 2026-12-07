package cli

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCLIFavoritesExpanded(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"id":1,"fid":1,"mid":42,"attr":1,"title":"收藏夹","cover":"https://i0.hdslb.com/c.jpg",
			"intro":"简介","media_count":2,"upper":{"name":"我"},
			"cnt_info":{"collect":1,"play":2,"thumb_up":3,"share":4}
		}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/list", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("keyword") != "go" || q.Get("order") != "view" || q.Get("type") != "0" || q.Get("tid") != "36" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"has_more":false,"medias":[
			{"id":123,"bvid":"BV1GJ411x7h7","title":"A","duration":60,"attr":0,"upper":{"name":"u"},"cnt_info":{"play":5}}
		]}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/ids", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":[{"id":123,"type":2,"bvid":"BV1GJ411x7h7"}]}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/batch-del", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/clean", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/move", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/copy", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/deal", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{}}`)
	})
	mux.HandleFunc("/x/v3/fav/folder/edit", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.PostForm.Get("intro") != "新简介" || r.PostForm.Get("cover") != "https://i0.hdslb.com/n.jpg" {
			http.Error(w, "bad edit form", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v3/fav/folder/collected/list", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"count":1,"list":[{
			"id":9,"title":"别人的","cover":"c","intro":"i","attr":1,"media_count":5,"upper":{"name":"a"}
		}]}}`)
	})

	_, out, _, err := runCLIWithCred(t, mux, "--json", "favorites", "info", "1")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	info := env.Data.(map[string]any)
	if info["title"] != "收藏夹" || info["privacy"].(float64) != 1 || info["media_count"].(float64) != 2 {
		t.Fatalf("unexpected info: %+v", info)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "1", "--keyword", "go", "--order", "view", "--tid", "36")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["keyword"] != "go" || data["tid"].(float64) != 36 ||
		len(data["items"].([]any)) != 1 {
		t.Fatalf("unexpected filtered content: %+v", data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "ids", "1")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if len(env.Data.([]any)) != 1 {
		t.Fatalf("unexpected ids: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "collected")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if len(env.Data.(map[string]any)["items"].([]any)) != 1 {
		t.Fatalf("unexpected collected: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "add", "1", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_add" {
		t.Fatalf("unexpected add: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "remove", "1", "BV1GJ411x7h7", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_delete" {
		t.Fatalf("unexpected remove: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "remove", "1", "123:2", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_delete" {
		t.Fatalf("unexpected numeric remove: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "move", "1", "2", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_move" {
		t.Fatalf("unexpected move: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "copy", "1", "2", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_copy" {
		t.Fatalf("unexpected copy: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "clean", "1", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "favorite_resource_clean" {
		t.Fatalf("unexpected clean: %+v", env.Data)
	}

	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorites", "edit", "1",
		"--intro", "新简介", "--cover", "https://i0.hdslb.com/n.jpg")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["action"] != "favorite_folder_edit" || data["intro"] != "新简介" ||
		!strings.Contains(data["cover"].(string), "n.jpg") {
		t.Fatalf("unexpected edit payload: %+v", data)
	}
}
