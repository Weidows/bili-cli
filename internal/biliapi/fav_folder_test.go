package biliapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"
)

func TestFavoriteFolderCRUD(t *testing.T) {
	var paths []string
	var forms []url.Values
	mux := http.NewServeMux()
	handler := func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		paths = append(paths, r.URL.Path)
		forms = append(forms, r.PostForm)
		io.WriteString(w, `{"code":0,"data":{"id":123}}`)
	}
	mux.HandleFunc("/x/v3/fav/folder/add", handler)
	mux.HandleFunc("/x/v3/fav/folder/edit", handler)
	mux.HandleFunc("/x/v3/fav/folder/del", handler)
	c := newTestClient(t, mux, nil)
	ctx := context.Background()

	id, err := c.CreateFavoriteFolder(ctx, "收藏", true)
	if err != nil {
		t.Fatal(err)
	}
	if id != 123 {
		t.Fatalf("folder id = %d", id)
	}
	if forms[0].Get("title") != "收藏" || forms[0].Get("privacy") != "1" || forms[0].Get("csrf") != "jct" {
		t.Fatalf("unexpected create form: %v", forms[0])
	}
	if err := c.EditFavoriteFolder(ctx, 123, "新名字", false); err != nil {
		t.Fatal(err)
	}
	if forms[1].Get("media_id") != "123" || forms[1].Get("title") != "新名字" || forms[1].Get("privacy") != "0" {
		t.Fatalf("unexpected edit form: %v", forms[1])
	}
	if err := c.DeleteFavoriteFolders(ctx, []int64{123, 456}); err != nil {
		t.Fatal(err)
	}
	if forms[2].Get("media_ids") != "123,456" {
		t.Fatalf("unexpected delete form: %v", forms[2])
	}
	if len(paths) != 3 {
		t.Fatalf("paths = %v", paths)
	}
}

func TestFavoriteFoldersPrivacy(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/v3/fav/folder/created/list-all", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"list":[
			{"id":1,"title":"公开","media_count":2,"attr":0},
			{"id":2,"title":"私密","media_count":3,"attr":1}
		]}}`)
	})
	c := newTestClient(t, mux, nil)
	folders, err := c.FavoriteFolders(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(folders) != 2 || folders[1].Privacy != 1 || folders[0].Privacy != 0 {
		t.Fatalf("unexpected folders: %+v", folders)
	}
}
