package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
)

func TestPlayStreamsPrefersAVCAndBestAudio(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("bvid") != "BV1GJ411x7h7" || q.Get("cid") != "456" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"dash":{"duration":60,
			"video":[
				{"id":80,"baseUrl":"https://cdn/1080-avc.m4s","backupUrl":["https://b/1080.m4s"],"bandwidth":1000,"codecs":"avc1.640028","width":1920,"height":1080},
				{"id":120,"baseUrl":"https://cdn/4k-av1.m4s","bandwidth":5000,"codecs":"av01.0.08M","width":3840,"height":2160}
			],
			"audio":[
				{"id":30216,"baseUrl":"https://cdn/audio-64.m4s","bandwidth":64},
				{"id":30280,"baseUrl":"https://cdn/audio-192.m4s","bandwidth":192}
			]}}}`)
	})
	c := newTestClient(t, mux, nil)
	streams, err := c.PlayStreams(context.Background(), "BV1GJ411x7h7", 456)
	if err != nil {
		t.Fatal(err)
	}
	if streams.Video == nil || streams.Video.URL != "https://cdn/1080-avc.m4s" ||
		streams.Video.QualityID != 80 || len(streams.Video.BackupURLs) != 1 {
		t.Fatalf("unexpected video stream: %+v", streams.Video)
	}
	if streams.Audio == nil || streams.Audio.URL != "https://cdn/audio-192.m4s" {
		t.Fatalf("unexpected audio stream: %+v", streams.Audio)
	}
	if streams.Duration != 60 {
		t.Fatalf("duration = %d", streams.Duration)
	}
}

func TestPlayStreamsDurlFallback(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"durl":[
			{"url":"https://cdn/combined.mp4","backup_url":["https://b/combined.mp4"]}
		]}}`)
	})
	c := newTestClient(t, mux, nil)
	streams, err := c.PlayStreams(context.Background(), "BV1GJ411x7h7", 456)
	if err != nil {
		t.Fatal(err)
	}
	if streams.CombinedURL != "https://cdn/combined.mp4" || len(streams.CombinedBackup) != 1 {
		t.Fatalf("unexpected combined stream: %+v", streams)
	}
}

func TestPlayStreamsAllowsSilentVideo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"dash":{"duration":3,
			"video":[{"id":80,"baseUrl":"https://cdn/silent.m4s","bandwidth":1000,"codecs":"avc1.640028"}],
			"audio":[]}}}`)
	})
	c := newTestClient(t, mux, nil)
	streams, err := c.PlayStreams(context.Background(), "BV1GJ411x7h7", 456)
	if err != nil {
		t.Fatal(err)
	}
	if streams.Video == nil || streams.Audio != nil {
		t.Fatalf("unexpected silent streams: %+v", streams)
	}
}

func TestPlayStreamsRejectsPreview(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{"is_preview":1,"dash":{"duration":10,
			"video":[{"id":80,"baseUrl":"https://cdn/preview.m4s","bandwidth":1000,"codecs":"avc1.640028"}],
			"audio":[{"id":30280,"baseUrl":"https://cdn/a.m4s","bandwidth":192}]}}}`)
	})
	c := newTestClient(t, mux, nil)
	_, err := c.PlayStreams(context.Background(), "BV1GJ411x7h7", 456)
	if !IsKind(err, KindPermissionDenied) {
		t.Fatalf("expected permission error, got %v", err)
	}
}

func TestPlayStreamsNoStreamIsPermissionDenied(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/x/player/wbi/playurl", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"code":0,"data":{}}`)
	})
	c := newTestClient(t, mux, nil)
	_, err := c.PlayStreams(context.Background(), "BV1GJ411x7h7", 456)
	if !IsKind(err, KindPermissionDenied) {
		t.Fatalf("expected permission error, got %v", err)
	}
}

func TestSeasonAndUGCSeasonParsing(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/x/polymer/web-space/seasons_archives_list", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("mid") != "946974" || q.Get("season_id") != "2046621" || q.Get("page_num") != "1" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"code":0,"data":{
			"meta":{"mid":946974,"season_id":2046621,"title":"样片日记","name":"合集·样片日记","cover":"c","description":"d","total":2},
			"page":{"total":2},
			"archives":[
				{"aid":1,"bvid":"BV1aaaaaaaaa","title":"A","duration":60,"pubdate":1700000000,"stat":{"view":10}},
				{"aid":2,"bvid":"BV1bbbbbbbbb","title":"B","duration":61,"pubdate":1700000001,"stat":{"view":20}}
			]}}`)
	})
	c := newTestClient(t, mux, nil)
	info, videos, err := c.Season(context.Background(), 946974, 2046621, 0)
	if err != nil {
		t.Fatal(err)
	}
	if info.Title != "样片日记" || info.Total != 2 || len(videos) != 2 || videos[1].Created != 1700000001 {
		t.Fatalf("unexpected season: %+v %+v", info, videos)
	}

	var detail VideoDetail
	raw := `{"bvid":"BV1be41127ft","aid":238588630,"cid":1,"title":"ep","ugc_season":{
		"id":2046621,"title":"样片日记","mid":946974,"ep_count":1,
		"sections":[{"id":1,"title":"正片","episodes":[
			{"bvid":"BV1be41127ft","aid":238588630,"cid":123,"page":1,"title":"ep1",
			 "arc":{"pubdate":1704877200,"duration":974,"title":"ep1"}}
		]}]}}`
	if err := jsonUnmarshalString(raw, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.UGCSeason == nil || detail.UGCSeason.ID != 2046621 ||
		len(detail.UGCSeason.Sections) != 1 || len(detail.UGCSeason.Sections[0].Episodes) != 1 {
		t.Fatalf("unexpected ugc season: %+v", detail.UGCSeason)
	}
	ep := detail.UGCSeason.Sections[0].Episodes[0]
	if ep.CID != 123 || ep.Pubdate != 1704877200 || ep.Duration != 974 {
		t.Fatalf("unexpected episode: %+v", ep)
	}
}

func jsonUnmarshalString(raw string, dst any) error {
	return json.Unmarshal([]byte(raw), dst)
}
