package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
)

// SearchUsers searches users by keyword.
func (c *Client) SearchUsers(ctx context.Context, keyword string, page int) ([]SearchUser, error) {
	data, err := c.search(ctx, keyword, "bili_user", page)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result []struct {
			Mid    flexInt64 `json:"mid"`
			Uname  string    `json:"uname"`
			Usign  string    `json:"usign"`
			Fans   flexInt64 `json:"fans"`
			Videos flexInt64 `json:"videos"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析用户搜索失败: %v", err).Wrap(err)
	}
	out := make([]SearchUser, 0, len(payload.Result))
	for _, u := range payload.Result {
		if u.Mid.Int64() <= 0 {
			continue
		}
		out = append(out, SearchUser{
			Mid:    u.Mid.Int64(),
			Name:   u.Uname,
			Sign:   u.Usign,
			Fans:   u.Fans.Int64(),
			Videos: u.Videos.Int64(),
		})
	}
	return out, nil
}

// SearchVideos searches videos by keyword.
func (c *Client) SearchVideos(ctx context.Context, keyword string, page int) ([]SearchVideo, error) {
	data, err := c.search(ctx, keyword, "video", page)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Result []struct {
			BVID     string     `json:"bvid"`
			Title    string     `json:"title"`
			Author   string     `json:"author"`
			Play     flexInt64  `json:"play"`
			Duration flexString `json:"duration"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析视频搜索失败: %v", err).Wrap(err)
	}
	out := make([]SearchVideo, 0, len(payload.Result))
	for _, v := range payload.Result {
		if v.BVID == "" {
			continue
		}
		out = append(out, SearchVideo{
			BVID:     v.BVID,
			Title:    v.Title,
			Author:   v.Author,
			Duration: string(v.Duration),
			Play:     v.Play.Int64(),
		})
	}
	return out, nil
}

func (c *Client) search(ctx context.Context, keyword, searchType string, page int) (json.RawMessage, error) {
	if page <= 0 {
		page = 1
	}
	params := withFingerprint(map[string]string{
		"keyword":      keyword,
		"search_type":  searchType,
		"page":         strconv.Itoa(page),
		"page_size":    "20",
		"web_location": "1430654",
	})
	return c.GetWBIWith(ctx, "/x/web-interface/wbi/search/type", params, requestMeta{
		Referer: "https://search.bilibili.com/",
	})
}
