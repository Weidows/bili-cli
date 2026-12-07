package biliapi

import (
	"compress/zlib"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestFavoriteVideoAddAndRemove(t *testing.T) {
	var forms []url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v3/fav/resource/deal", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		forms = append(forms, r.PostForm)
		io.WriteString(w, `{"code":0,"data":{}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.FavoriteVideo(ctx, 80433022, 12345, false); err != nil {
		t.Fatal(err)
	}
	if err := c.FavoriteVideo(ctx, 80433022, 12345, true); err != nil {
		t.Fatal(err)
	}
	if len(forms) != 2 {
		t.Fatalf("requests = %d, want 2", len(forms))
	}
	add := forms[0]
	if add.Get("rid") != "80433022" || add.Get("type") != "2" ||
		add.Get("add_media_ids") != "12345" || add.Get("del_media_ids") != "" ||
		add.Get("csrf") != "jct" || add.Get("platform") != "web" {
		t.Fatalf("unexpected add form: %v", add)
	}
	del := forms[1]
	if del.Get("del_media_ids") != "12345" || del.Get("add_media_ids") != "" {
		t.Fatalf("unexpected remove form: %v", del)
	}
}

func TestWatchLaterAddRemoveClear(t *testing.T) {
	var paths []string
	var forms []url.Values
	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		paths = append(paths, r.URL.Path)
		forms = append(forms, r.PostForm)
		io.WriteString(w, `{"code":0}`)
	}
	mux.HandleFunc("/x/v2/history/toview/add", handler)
	mux.HandleFunc("/x/v2/history/toview/del", handler)
	mux.HandleFunc("/x/v2/history/toview/clear", handler)
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.AddWatchLater(ctx, 123); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveWatchLater(ctx, 123); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearWatchLater(ctx); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 3 {
		t.Fatalf("requests = %d, want 3", len(paths))
	}
	if forms[0].Get("aid") != "123" || forms[0].Get("csrf") != "jct" {
		t.Fatalf("unexpected add form: %v", forms[0])
	}
	if forms[1].Get("aid") != "123" {
		t.Fatalf("unexpected remove form: %v", forms[1])
	}
	if forms[2].Get("csrf") != "jct" || forms[2].Get("aid") != "" {
		t.Fatalf("unexpected clear form: %v", forms[2])
	}
}

func TestHistoryDeleteAndClear(t *testing.T) {
	var forms []url.Values
	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		forms = append(forms, r.PostForm)
		io.WriteString(w, `{"code":0}`)
	}
	mux.HandleFunc("/x/v2/history/delete", handler)
	mux.HandleFunc("/x/v2/history/clear", handler)
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.DeleteHistory(ctx, 540580868); err != nil {
		t.Fatal(err)
	}
	if err := c.ClearHistory(ctx); err != nil {
		t.Fatal(err)
	}
	if forms[0].Get("kid") != "archive_540580868" || forms[0].Get("csrf") != "jct" {
		t.Fatalf("unexpected delete form: %v", forms[0])
	}
	if forms[1].Get("csrf") != "jct" {
		t.Fatalf("unexpected clear form: %v", forms[1])
	}
}

func TestFollowUnfollowAndFans(t *testing.T) {
	var acts []string
	mux := http.NewServeMux()
	mux.HandleFunc("/x/relation/modify", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		acts = append(acts, r.PostForm.Get("act"))
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/relation/fans", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("vmid") != "42" || q.Get("pn") != "2" || q.Get("ps") != "20" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"total":187,"list":[{"mid":7,"uname":"f1","sign":"s1"}]}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.Follow(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if err := c.Unfollow(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if len(acts) != 2 || acts[0] != "1" || acts[1] != "2" {
		t.Fatalf("unexpected relation acts: %v", acts)
	}
	page, err := c.Fans(ctx, 42, 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 187 || len(page.Items) != 1 || page.Items[0].Name != "f1" {
		t.Fatalf("unexpected fans page: %+v", page)
	}
}

func TestLikeCommentAndReply(t *testing.T) {
	var actions []string
	var replyForm url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v2/reply/action", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		actions = append(actions, r.PostForm.Get("action"))
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/v2/reply/add", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		replyForm = r.PostForm
		io.WriteString(w, `{"code":0,"data":{"rpid":999,"rpid_str":"999"}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.LikeComment(ctx, 80433022, 123, false); err != nil {
		t.Fatal(err)
	}
	if err := c.LikeComment(ctx, 80433022, 123, true); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 || actions[0] != "1" || actions[1] != "0" {
		t.Fatalf("unexpected comment actions: %v", actions)
	}
	id, err := c.ReplyComment(ctx, 80433022, 0, 123, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if id != "999" {
		t.Fatalf("reply id = %q", id)
	}
	if replyForm.Get("oid") != "80433022" || replyForm.Get("parent") != "123" ||
		replyForm.Get("root") != "0" || replyForm.Get("message") != "hello" ||
		replyForm.Get("csrf") != "jct" {
		t.Fatalf("unexpected reply form: %v", replyForm)
	}
	if _, err := c.ReplyComment(ctx, 80433022, 0, 123, strings.Repeat("x", 1001)); err == nil {
		t.Fatal("expected length validation error")
	}
}

func TestLikeDynamicAndDetail(t *testing.T) {
	var ups []string
	mux := http.NewServeMux()
	mux.HandleFunc("/x/dynamic/feed/dyn/thumb", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		ups = append(ups, r.PostForm.Get("up"))
		io.WriteString(w, `{"code":0}`)
	})
	mux.HandleFunc("/x/polymer/web-dynamic/v1/detail", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("id") != "777" {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"item":{
			"id_str":"777","type":"DYNAMIC_TYPE_WORD",
			"modules":{
				"module_author":{"name":"up","pub_ts":1700000000,"pub_time":"刚刚"},
				"module_dynamic":{"desc":{"text":"hello dynamic"}},
				"module_stat":{"like":{"count":3},"comment":{"count":2}}
			}}}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	if err := c.LikeDynamic(ctx, "777", false); err != nil {
		t.Fatal(err)
	}
	if err := c.LikeDynamic(ctx, "777", true); err != nil {
		t.Fatal(err)
	}
	if len(ups) != 2 || ups[0] != "1" || ups[1] != "2" {
		t.Fatalf("unexpected thumb ups: %v", ups)
	}
	item, err := c.DynamicDetail(ctx, "777")
	if err != nil {
		t.Fatal(err)
	}
	if item.ID != "777" || item.Text != "hello dynamic" || item.Like != 3 || item.Comment != 2 {
		t.Fatalf("unexpected dynamic: %+v", item)
	}
}

func TestVideoTagsAndZoneVideos(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/tag/archive/tags", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("bvid") != "BV1GJ411x7h7" {
			http.Error(w, "bad bvid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":[{"tag_id":1,"tag_name":"MV"},{"tag_id":2,"tag_name":"音乐"}]}`)
	})
	mux.HandleFunc("/x/web-interface/newlist", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("rid") != "1" || q.Get("pn") != "2" || q.Get("ps") != "3" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"archives":[
			{"bvid":"BV1aaaaaaaaa","aid":1,"title":"A","duration":60,"tid":1,"tname":"动画",
			 "owner":{"mid":9,"name":"u"},"stat":{"view":10}}
		]}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	tags, err := c.VideoTags(ctx, "BV1GJ411x7h7")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 || tags[0].Name != "MV" {
		t.Fatalf("unexpected tags: %+v", tags)
	}
	videos, err := c.ZoneVideos(ctx, 1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 1 || videos[0].BVID != "BV1aaaaaaaaa" || videos[0].TID != 1 {
		t.Fatalf("unexpected zone videos: %+v", videos)
	}
}

func TestRankVideosZoneRid(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/ranking", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("rid") != "1" {
			http.Error(w, "bad rid", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"list":[
			{"aid":"2","bvid":"BV1aaaaaaaaa","title":"A","author":"u","duration":"01:00","play":10,"video_review":2,"coins":3,"pts":4,"mid":9}
		]}}`)
	})
	c := newTestClient(t, mux, nil)
	list, err := c.RankVideos(context.Background(), 1, 3, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].BVID != "BV1aaaaaaaaa" || list[0].Stat.View != 10 || list[0].Score != 4 {
		t.Fatalf("unexpected ranking: %+v", list)
	}
}

func TestDanmakuDeflate(t *testing.T) {
	xmlData := `<?xml version="1.0" encoding="UTF-8"?><i><d p="1.50000,1,25,16777215,1700000000,0,abc,111">hello</d><d p="0.50000,5,25,255,1700000001,0,def,222">top</d></i>`
	var buf strings.Builder
	zw := zlib.NewWriter(&buf)
	zw.Write([]byte(xmlData))
	zw.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v1/dm/list.so", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("oid") != "123" {
			http.Error(w, "bad oid", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Encoding", "deflate")
		w.Write([]byte(buf.String()))
	})
	c := newTestClient(t, mux, nil)
	items, err := c.Danmaku(context.Background(), 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].Text != "top" || items[0].Mode != 5 || items[0].Color != 255 {
		t.Fatalf("unexpected first danmaku: %+v", items[0])
	}
	if items[1].Text != "hello" || items[1].Time != 1.5 {
		t.Fatalf("unexpected second danmaku: %+v", items[1])
	}
}

func TestMessagesAndUnread(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/im/web/msgfeed/unread", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"at":3,"reply":4,"recv_like":10,"sys_msg":2,"up":1}}`)
	})
	mux.HandleFunc("/x/msgfeed/like", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"items":[{"id":10,"users":[{"mid":1,"nickname":"a"},{"mid":2,"nickname":"b"}],
				"item":{"subject_id":5,"title":"liked"},"counts":2,"like_time":1700000002}],
			"cursor":{"is_end":true,"id":10,"time":1700000002}
		}}`)
	})
	mux.HandleFunc("/x/msgfeed/reply", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("platform") != "web" || q.Get("id") != "5" || q.Get("reply_time") != "6" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{
			"items":[{"id":9,"user":{"mid":7,"nickname":"u"},"item":{
				"type":"reply","business":"评论","title":"t","uri":"https://x","subject_id":1,"root_id":2,"source_id":3,"target_id":4
			},"reply_time":1700000000}],
			"cursor":{"is_end":false,"id":8,"time":1700000001}
		}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	unread, err := c.Unread(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if unread.At != 3 || unread.Reply != 4 || unread.Like != 10 || unread.System != 2 || unread.UP != 1 {
		t.Fatalf("unexpected unread: %+v", unread)
	}
	page, err := c.Messages(ctx, "reply", 5, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].UserName != "u" || page.Items[0].Title != "t" {
		t.Fatalf("unexpected messages: %+v", page)
	}
	if page.NextID != 8 || page.NextTime != 1700000001 || page.IsEnd {
		t.Fatalf("unexpected cursor: %+v", page)
	}
	likePage, err := c.Messages(ctx, "like", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(likePage.Items) != 1 || likePage.Items[0].UserName != "a、b" ||
		likePage.Items[0].Count != 2 || likePage.Items[0].Time != 1700000002 {
		t.Fatalf("unexpected like message: %+v", likePage.Items)
	}
}

func TestCreatorStatsAndVideos(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web/index/stat", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{
			"total_click":100,"total_fans":50,"total_like":20,"total_coin":10,"total_fav":5,
			"total_share":4,"total_reply":3,"total_dm":2,"total_elec":1,
			"incr_click":8,"incr_fans":6,"inc_like":4,"inc_coin":3,"inc_fav":2,
			"inc_share":1,"incr_reply":1,"incr_dm":1,"inc_elec":1
		}}`)
	})
	mux.HandleFunc("/x2/creative/web/archives/sp", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("pn") != "1" || q.Get("ps") != "2" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{
			"arc_audits":[{
				"Archive":{"aid":1,"bvid":"BV1aaaaaaaaa","title":"A","state":0,"state_desc":"已通过","duration":60,"pubdate":1700000000},
				"stat":{"view":10,"like":2,"coin":1,"fav":1,"share":1,"reply":1,"danmaku":1}
			}],
			"page":{"total":1}
		}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	stats, err := c.CreatorStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalClick != 100 || stats.TotalFans != 50 || stats.IncClick != 8 || stats.IncLike != 4 {
		t.Fatalf("unexpected creator stats: %+v", stats)
	}
	page, err := c.CreatorVideos(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].BVID != "BV1aaaaaaaaa" ||
		page.Items[0].Play != 10 || page.Items[0].StateDesc != "已通过" {
		t.Fatalf("unexpected creator videos: %+v", page)
	}
}
