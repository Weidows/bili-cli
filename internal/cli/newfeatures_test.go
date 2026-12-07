package cli

import (
	"fmt"
	"io"
	"net/http"
	"testing"
)

func TestCLIVideoTagsAndCategory(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"bvid":"BV1GJ411x7h7","aid":80433022,"cid":137649199,
			"title":"测试视频","duration":60,"tid":1,"tname":"动画","tid_v2":1005,"tname_v2":"动画",
			"owner":{"mid":7,"name":"UP"},"stat":{"view":1}}}`)
	})
	mux.HandleFunc("/x/tag/archive/tags", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":[{"tag_id":1,"tag_name":"MV"},{"tag_id":2,"tag_name":"音乐"}]}`)
	})
	_, out, _, err := runCLI(t, mux, "--json", "video", "BV1GJ411x7h7", "--tags")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	video := data["video"].(map[string]any)
	category := video["category"].(map[string]any)
	if category["id"].(float64) != 1 || category["name"] != "动画" {
		t.Fatalf("unexpected category: %+v", category)
	}
	tags := data["tags"].([]any)
	if len(tags) != 2 || tags[0].(map[string]any)["name"] != "MV" {
		t.Fatalf("unexpected tags: %+v", tags)
	}
}

func TestCLIZonesRegionAndZoneRank(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/newlist", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("rid") != "1" {
			http.Error(w, "bad rid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"archives":[
			{"bvid":"BV1aaaaaaaaa","aid":1,"title":"A","duration":60,"tid":1,"tname":"动画",
			 "owner":{"mid":9,"name":"u"},"stat":{"view":10}}
		]}}`)
	})
	mux.HandleFunc("/x/web-interface/ranking", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("rid") != "1" {
			http.Error(w, "bad rid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"list":[
			{"aid":"2","bvid":"BV1aaaaaaaaa","title":"A","author":"u","duration":"01:00","play":10,"video_review":2,"coins":3,"pts":4,"mid":9}
		]}}`)
	})

	_, out, _, err := runCLI(t, mux, "--json", "zones")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if len(env.Data.([]any)) != 21 {
		t.Fatalf("zones count = %d", len(env.Data.([]any)))
	}

	_, out, _, err = runCLI(t, mux, "--json", "region", "1", "--max", "2")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["zone"].(float64) != 1 || data["zone_name"] != "动画" ||
		len(data["items"].([]any)) != 1 {
		t.Fatalf("unexpected region payload: %+v", data)
	}

	_, out, _, err = runCLI(t, mux, "--json", "rank", "--zone", "动画", "--max", "1")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data = env.Data.(map[string]any)
	if data["zone"].(float64) != 1 || data["zone_name"] != "动画" ||
		len(data["items"].([]any)) != 1 {
		t.Fatalf("unexpected zone rank payload: %+v", data)
	}
}

func TestCLIDanmaku(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", videoHandler)
	mux.HandleFunc("/x/v1/dm/list.so", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?><i>
			<d p="1.5,1,25,16777215,1700000000,0,abc,111">hello</d>
			<d p="0.5,5,25,255,1700000001,0,def,222">top</d></i>`)
	})
	_, out, _, err := runCLI(t, mux, "--json", "danmaku", "BV1GJ411x7h7", "--max", "5")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["total"].(float64) != 2 || data["count"].(float64) != 2 {
		t.Fatalf("unexpected danmaku counts: %+v", data)
	}
	items := data["items"].([]any)
	first := items[0].(map[string]any)
	if first["text"] != "top" || first["mode_text"] != "顶部" || first["color_hex"] != "#0000FF" {
		t.Fatalf("unexpected danmaku item: %+v", first)
	}
}

func TestCLIDynamicShow(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/polymer/web-dynamic/v1/detail", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "777" {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{"item":{"id_str":"777","type":"DYNAMIC_TYPE_WORD",
			"modules":{"module_author":{"name":"up","pub_ts":1700000000},
			"module_dynamic":{"desc":{"text":"hello"}},
			"module_stat":{"like":{"count":3},"comment":{"count":2}}}}}}`)
	})
	_, out, _, err := runCLI(t, mux, "--json", "dynamic-show", "777")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	item := env.Data.(map[string]any)["item"].(map[string]any)
	if item["id"] != "777" || item["text"] != "hello" {
		t.Fatalf("unexpected dynamic: %+v", item)
	}
}

func baseVideoMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", navHandler)
	mux.HandleFunc("/x/web-interface/view", videoHandler)
	return mux
}

func TestCLIFavorite(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v3/fav/resource/deal", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{}}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "favorite", "BV1GJ411x7h7", "--folder", "123")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "favorite" || data["folder_id"].(float64) != 123 || data["aid"].(float64) != 123 {
		t.Fatalf("unexpected favorite payload: %+v", data)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "favorite", "BV1GJ411x7h7", "--folder", "123", "--undo")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "unfavorite" {
		t.Fatalf("unexpected unfavorite payload: %+v", env.Data)
	}
}

func TestCLIWatchLaterAdd(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v2/history/toview/add", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "watch-later", "add", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "watch_later_add" || data["aid"].(float64) != 123 {
		t.Fatalf("unexpected watch-later payload: %+v", data)
	}
}

func TestCLIHistoryDelete(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v2/history/delete", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "history", "delete", "BV1GJ411x7h7", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "history_delete" || data["aid"].(float64) != 123 {
		t.Fatalf("unexpected history delete payload: %+v", data)
	}
}

func TestCLICommentLikeAndReply(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v2/reply/action", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v2/reply/add", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"rpid":999,"rpid_str":"999"}}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "comment-like", "BV1GJ411x7h7", "555")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "comment_like" {
		t.Fatalf("unexpected comment like: %+v", env.Data)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "comment-reply", "BV1GJ411x7h7", "555", "hello")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "comment_reply" || data["new_rpid"] != "999" {
		t.Fatalf("unexpected comment reply: %+v", data)
	}
}

func TestCLIDynamicLike(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/dynamic/feed/dyn/thumb", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "dynamic-like", "777")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "dynamic_like" {
		t.Fatalf("unexpected dynamic like: %+v", env.Data)
	}
}

func TestCLIFollow(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/relation/modify", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "follow", "7")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["action"] != "follow" || data["uid"].(float64) != 7 {
		t.Fatalf("unexpected follow payload: %+v", data)
	}
}

func TestCLIFans(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/relation/fans", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("vmid") != "42" {
			http.Error(w, "bad vmid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"total":1,"list":[{"mid":7,"uname":"f1","sign":"s1"}]}}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "fans")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["total"].(float64) != 1 || len(data["items"].([]any)) != 1 {
		t.Fatalf("unexpected fans payload: %+v", data)
	}
}

func TestCLIUnreadAndMessages(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/im/web/msgfeed/unread", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"at":3,"reply":4,"recv_like":10,"sys_msg":2,"up":1}}`)
	})
	mux.HandleFunc("/x/msgfeed/reply", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"items":[{"id":9,"user":{"mid":7,"nickname":"u"},"item":{
				"type":"reply","title":"t","uri":"https://x"
			},"reply_time":1700000000}],
			"cursor":{"is_end":false,"id":8,"time":1700000001}
		}}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "unread")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["system"].(float64) != 2 {
		t.Fatalf("unexpected unread: %+v", env.Data)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "messages", "--type", "reply", "--max", "1")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	items := data["items"].([]any)
	next := data["next"].(map[string]any)
	if len(items) != 1 || next["id"].(float64) != 8 || next["is_end"].(bool) {
		t.Fatalf("unexpected messages payload: %+v", data)
	}
}

func TestCLICreator(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/web/index/stat", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"total_click":100,"total_fans":50,"total_like":20,"incr_click":8}}`)
	})
	mux.HandleFunc("/x2/creative/web/archives/sp", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"arc_audits":[{"Archive":{"aid":1,"bvid":"BV1aaaaaaaaa","title":"A","state":0,"state_desc":"已通过","duration":60},"stat":{"view":10}}],
			"page":{"total":1}
		}}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "creator")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	stats := env.Data.(map[string]any)["stats"].(map[string]any)
	if stats["total_click"].(float64) != 100 || stats["inc_click"].(float64) != 8 {
		t.Fatalf("unexpected creator stats: %+v", stats)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "creator-videos", "--max", "1")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	data := env.Data.(map[string]any)
	if data["total"].(float64) != 1 || len(data["items"].([]any)) != 1 {
		t.Fatalf("unexpected creator videos: %+v", data)
	}
}

func TestCLIWatchLaterRemoveAndClear(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v2/history/toview/del", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v2/history/toview/clear", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "watch-later", "remove", "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "watch_later_remove" {
		t.Fatalf("unexpected remove payload: %+v", env.Data)
	}
	_, out, _, err = runCLIWithCred(t, mux, "--json", "watch-later", "clear", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env = decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "watch_later_clear" {
		t.Fatalf("unexpected clear payload: %+v", env.Data)
	}
}

func TestCLIHistoryClear(t *testing.T) {
	mux := baseVideoMux()
	mux.HandleFunc("/x/v2/history/clear", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0}`)
	})
	_, out, _, err := runCLIWithCred(t, mux, "--json", "history", "clear", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	env := decodeEnvelope(t, out.Bytes())
	if env.Data.(map[string]any)["action"] != "history_clear" {
		t.Fatalf("unexpected history clear payload: %+v", env.Data)
	}
}
