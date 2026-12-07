package biliapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"
)

func TestFavoriteFolderInfoAndFilteredContent(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v3/fav/folder/info", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("media_id") != "1052622027" {
			http.Error(w, "bad media_id", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{
			"id":1052622027,"fid":10526220,"mid":686127,"attr":23,
			"title":"测试收藏夹","cover":"https://i0.hdslb.com/cover.jpg","intro":"简介",
			"media_count":28,"fav_state":1,"like_state":0,"ctime":1598884758,"mtime":1598884758,
			"upper":{"mid":686127,"name":"UP"},"cnt_info":{"collect":10,"play":20,"thumb_up":3,"share":1}
		}}`)
	})
	mux.HandleFunc("/x/v3/fav/resource/list", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("media_id") != "1052622027" || q.Get("pn") != "2" || q.Get("ps") != "20" ||
			q.Get("keyword") != "go" || q.Get("order") != "view" || q.Get("type") != "1" || q.Get("tid") != "36" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"has_more":true,"medias":[
			{"id":371494037,"bvid":"BV1CZ4y1T7gC","title":"A","duration":60,"attr":0,
			 "fav_time":1700000000,"pubtime":1600000000,"upper":{"name":"u"},"cnt_info":{"play":123}},
			{"id":371494038,"bvid":"","title":"已失效","duration":0,"attr":9,
			 "upper":{"name":""},"cnt_info":{"play":0}}
		]}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	info, err := c.FavoriteFolderInfo(ctx, 1052622027)
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "测试收藏夹" || info.Privacy != 1 || info.Default || info.MediaCount != 28 ||
		info.UpperName != "UP" || info.Play != 20 || info.Collect != 10 {
		t.Fatalf("unexpected folder info: %+v", info)
	}
	page, err := c.FavoriteContentFiltered(ctx, 1052622027, FavoriteContentOptions{
		Page: 2, PageSize: 20, Keyword: "go", Order: "view", Scope: 1, TID: 36,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !page.HasMore || len(page.Media) != 2 {
		t.Fatalf("unexpected page: %+v", page)
	}
	if page.Media[0].Play != 123 || page.Media[0].AID != 371494037 || page.Media[0].Invalid {
		t.Fatalf("unexpected media: %+v", page.Media[0])
	}
	if !page.Media[1].Invalid || page.Media[1].AID != 371494038 {
		t.Fatalf("unexpected invalid media: %+v", page.Media[1])
	}
}

func TestFavoriteResourceActionsAndCollected(t *testing.T) {
	var forms []url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v3/fav/resource/ids", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("media_id") != "1" {
			http.Error(w, "bad media_id", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":[
			{"id":11,"type":2,"bvid":"BV1aaaaaaaaa"},
			{"id":12,"type":12,"bvid":""}
		]}`)
	})
	handler := func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		forms = append(forms, r.PostForm)
		io.WriteString(w, `{"code":0}`)
	}
	mux.HandleFunc("/x/v3/fav/resource/batch-del", handler)
	mux.HandleFunc("/x/v3/fav/resource/clean", handler)
	mux.HandleFunc("/x/v3/fav/resource/move", handler)
	mux.HandleFunc("/x/v3/fav/resource/copy", handler)
	mux.HandleFunc("/x/v3/fav/folder/collected/list", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("up_mid") != "42" || q.Get("pn") != "1" || q.Get("ps") != "20" || q.Get("platform") != "web" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"count":1,"list":[{
			"id":9,"title":"别人的收藏夹","cover":"c","intro":"i","attr":1,"media_count":5,
			"upper":{"name":"author"}
		}]}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()
	refs, err := c.FavoriteResourceIDs(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 || refs[0].BVID != "BV1aaaaaaaaa" || refs[1].Type != 12 {
		t.Fatalf("unexpected refs: %+v", refs)
	}
	if err := c.BatchDeleteFavoriteResources(ctx, 1, refs); err != nil {
		t.Fatal(err)
	}
	if forms[0].Get("resources") != "11:2,12:12" || forms[0].Get("media_id") != "1" ||
		forms[0].Get("csrf") != "jct" {
		t.Fatalf("unexpected batch-del form: %v", forms[0])
	}
	if err := c.CleanFavoriteFolder(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if forms[1].Get("media_id") != "1" || forms[1].Get("csrf") != "jct" {
		t.Fatalf("unexpected clean form: %v", forms[1])
	}
	if err := c.MoveFavoriteResources(ctx, 1, 2, refs); err != nil {
		t.Fatal(err)
	}
	if forms[2].Get("src_media_id") != "1" || forms[2].Get("tar_media_id") != "2" {
		t.Fatalf("unexpected move form: %v", forms[2])
	}
	if err := c.CopyFavoriteResources(ctx, 1, 2, refs); err != nil {
		t.Fatal(err)
	}
	if forms[3].Get("src_media_id") != "1" || forms[3].Get("tar_media_id") != "2" {
		t.Fatalf("unexpected copy form: %v", forms[3])
	}
	collected, err := c.CollectedFavoriteFolders(ctx, 42, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if collected.Total != 1 || len(collected.Items) != 1 || collected.Items[0].Privacy != 1 ||
		collected.Items[0].UpperName != "author" {
		t.Fatalf("unexpected collected: %+v", collected)
	}
}
