package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

var messageEndpoints = map[string]struct {
	path    string
	timeKey string
}{
	"reply": {path: "/x/msgfeed/reply", timeKey: "reply_time"},
	"at":    {path: "/x/msgfeed/at", timeKey: "reply_time"},
	"like":  {path: "/x/msgfeed/like", timeKey: "like_time"},
}

// MessageKinds lists supported notification types.
var MessageKinds = []string{"reply", "at", "like"}

// Unread fetches notification counters from the new web endpoint, with the
// legacy /x/msgfeed/unread endpoint as a fallback.
func (c *Client) Unread(ctx context.Context) (*UnreadCounts, error) {
	params := map[string]string{"build": "0", "mobi_app": "web"}
	data, err := c.GetURL(ctx, c.vcURL+"/x/im/web/msgfeed/unread", params, requestMeta{
		Referer: "https://message.bilibili.com/",
	})
	if err != nil {
		c.logf("新未读接口失败，回退旧接口: %v", err)
		data, err = c.Get(ctx, "/x/msgfeed/unread", params)
		if err != nil {
			return nil, err
		}
	}
	var raw struct {
		At        flexInt64 `json:"at"`
		Reply     flexInt64 `json:"reply"`
		Like      flexInt64 `json:"like"`
		RecvLike  flexInt64 `json:"recv_like"`
		RecvReply flexInt64 `json:"recv_reply"`
		System    flexInt64 `json:"sys_msg"`
		UP        flexInt64 `json:"up"`
		Coin      flexInt64 `json:"coin"`
		Danmu     flexInt64 `json:"danmu"`
		Danmaku   flexInt64 `json:"danmaku"`
		Favorite  flexInt64 `json:"favorite"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析未读数失败: %v", err).Wrap(err)
	}
	like := raw.RecvLike.Int64()
	if like == 0 {
		like = raw.Like.Int64()
	}
	reply := raw.RecvReply.Int64()
	if reply == 0 {
		reply = raw.Reply.Int64()
	}
	danmaku := raw.Danmu.Int64()
	if danmaku == 0 {
		danmaku = raw.Danmaku.Int64()
	}
	return &UnreadCounts{
		Reply:     reply,
		At:        raw.At.Int64(),
		Like:      like,
		System:    raw.System.Int64(),
		UP:        raw.UP.Int64(),
		Coin:      raw.Coin.Int64(),
		Danmaku:   danmaku,
		Favorite:  raw.Favorite.Int64(),
		RecvReply: raw.RecvReply.Int64(),
		RecvLike:  raw.RecvLike.Int64(),
	}, nil
}

// Messages fetches one page of notifications. id/time are the cursor values
// returned by the previous page; pass zero for the newest page.
func (c *Client) Messages(ctx context.Context, kind string, id, timeCursor int64) (*MessagePage, error) {
	spec, ok := messageEndpoints[kind]
	if !ok {
		return nil, NewError(KindInvalidInput, "不支持的消息类型: %s（可选 reply/at/like）", kind)
	}
	params := map[string]string{
		"platform":   "web",
		"mobi_app":   "web",
		"build":      "0",
		"id":         strconv.FormatInt(id, 10),
		spec.timeKey: strconv.FormatInt(timeCursor, 10),
	}
	data, err := c.Get(ctx, spec.path, params)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Items []struct {
			ID   flexInt64 `json:"id"`
			User struct {
				Mid      flexInt64 `json:"mid"`
				Nickname string    `json:"nickname"`
				Uname    string    `json:"uname"`
			} `json:"user"`
			Users []struct {
				Mid      flexInt64 `json:"mid"`
				Nickname string    `json:"nickname"`
				Uname    string    `json:"uname"`
			} `json:"users"`
			Item struct {
				SubjectID  flexInt64 `json:"subject_id"`
				RootID     flexInt64 `json:"root_id"`
				SourceID   flexInt64 `json:"source_id"`
				TargetID   flexInt64 `json:"target_id"`
				Type       string    `json:"type"`
				Business   string    `json:"business"`
				BusinessID flexInt64 `json:"business_id"`
				Title      string    `json:"title"`
				Desc       string    `json:"desc"`
				Content    string    `json:"content"`
				URI        string    `json:"uri"`
			} `json:"item"`
			ReplyTime flexInt64 `json:"reply_time"`
			LikeTime  flexInt64 `json:"like_time"`
			Time      flexInt64 `json:"time"`
			Counts    flexInt64 `json:"counts"`
		} `json:"items"`
		Cursor struct {
			IsEnd bool      `json:"is_end"`
			ID    flexInt64 `json:"id"`
			Time  flexInt64 `json:"time"`
		} `json:"cursor"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析消息列表失败: %v", err).Wrap(err)
	}
	page := &MessagePage{
		Items:    make([]MessageItem, 0, len(payload.Items)),
		NextID:   payload.Cursor.ID.Int64(),
		NextTime: payload.Cursor.Time.Int64(),
		IsEnd:    payload.Cursor.IsEnd,
	}
	for _, it := range payload.Items {
		name := it.User.Nickname
		if name == "" {
			name = it.User.Uname
		}
		userID := it.User.Mid.Int64()
		if name == "" && len(it.Users) > 0 {
			names := make([]string, 0, len(it.Users))
			for _, u := range it.Users {
				n := u.Nickname
				if n == "" {
					n = u.Uname
				}
				if n != "" {
					names = append(names, n)
				}
			}
			if len(names) > 0 {
				name = strings.Join(names, "、")
			}
			userID = it.Users[0].Mid.Int64()
		}
		ts := it.ReplyTime.Int64()
		if ts == 0 {
			ts = it.LikeTime.Int64()
		}
		if ts == 0 {
			ts = it.Time.Int64()
		}
		typ := strings.TrimSpace(it.Item.Type)
		if typ == "" {
			typ = kind
		}
		text := strings.TrimSpace(it.Item.Desc)
		if text == "" {
			text = strings.TrimSpace(it.Item.Content)
		}
		page.Items = append(page.Items, MessageItem{
			ID:        it.ID.Int64(),
			Type:      typ,
			UserID:    userID,
			UserName:  name,
			Title:     it.Item.Title,
			Text:      text,
			URI:       it.Item.URI,
			Time:      ts,
			Business:  it.Item.Business,
			SubjectID: it.Item.SubjectID.Int64(),
			RootID:    it.Item.RootID.Int64(),
			SourceID:  it.Item.SourceID.Int64(),
			TargetID:  it.Item.TargetID.Int64(),
			Count:     it.Counts.Int64(),
		})
	}
	return page, nil
}
