package biliapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestIMSessionsMessagesAndSend(t *testing.T) {
	var sendForm url.Values
	var sendQuery url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/x/web-interface/nav", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, testNavPayload())
	})
	mux.HandleFunc("/session_svr/v1/session_svr/get_sessions", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("session_type") != "4" || q.Get("mobi_app") != "web" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"has_more":1,"session_list":[
			{"talker_id":7,"session_type":1,"unread_count":2,"session_ts":1700000000000000,
			 "last_msg":{"sender_uid":7,"receiver_id":42,"msg_type":1,"content":"{\"content\":\"hi\"}","timestamp":1700000000}}
		]}}`)
	})
	mux.HandleFunc("/account/v1/user/cards", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("uids") != "7" {
			http.Error(w, "bad uids", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":[{"mid":7,"name":"alice"}]}`)
	})
	mux.HandleFunc("/svr_sync/v1/svr_sync/fetch_session_msgs", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("talker_id") != "7" || q.Get("session_type") != "1" {
			http.Error(w, "bad query", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"code":0,"data":{"has_more":0,"min_seqno":1,"max_seqno":2,"messages":[
			{"sender_uid":42,"receiver_id":7,"msg_type":1,"content":"{\"content\":\"me too\"}","msg_seqno":2,"timestamp":1700000002},
			{"sender_uid":7,"receiver_id":42,"msg_type":1,"content":"{\"content\":\"hi\"}","msg_seqno":1,"timestamp":1700000001}
		]}}`)
	})
	mux.HandleFunc("/web_im/v1/web_im/send_msg", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		sendForm = r.PostForm
		sendQuery = r.URL.Query()
		io.WriteString(w, `{"code":0,"data":{"msg_key":123456}}`)
	})
	c := newTestClient(t, mux, nil)
	ctx := context.Background()

	page, err := c.Sessions(ctx, 4, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Sessions) != 1 || page.Sessions[0].TalkerID != 7 || page.Sessions[0].LastText != "hi" ||
		page.Sessions[0].SessionTS != 1700000000 || !page.HasMore {
		t.Fatalf("unexpected sessions: %+v", page)
	}

	names := c.UserCards(ctx, []int64{7})
	if names[7] != "alice" {
		t.Fatalf("unexpected cards: %v", names)
	}

	history, err := c.PrivateMessages(ctx, 7, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Messages) != 2 {
		t.Fatalf("messages = %d", len(history.Messages))
	}
	if history.Messages[0].Text != "hi" || history.Messages[0].FromMe {
		t.Fatalf("unexpected first message: %+v", history.Messages[0])
	}
	if history.Messages[1].Text != "me too" || !history.Messages[1].FromMe {
		t.Fatalf("unexpected second message: %+v", history.Messages[1])
	}

	key, err := c.SendPrivateMessage(ctx, 7, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if key != 123456 {
		t.Fatalf("msg_key = %d", key)
	}
	if sendForm.Get("msg[sender_uid]") != "42" || sendForm.Get("msg[receiver_id]") != "7" ||
		sendForm.Get("csrf") != "jct" || !strings.Contains(sendForm.Get("msg[content]"), "hello") {
		t.Fatalf("unexpected send form: %v", sendForm)
	}
	if sendQuery.Get("w_rid") == "" || sendQuery.Get("wts") == "" || sendQuery.Get("w_receiver_id") != "7" {
		t.Fatalf("unexpected signed query: %v", sendQuery)
	}
}
