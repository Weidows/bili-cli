package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
)

// HotVideos fetches the popular-video feed.
func (c *Client) HotVideos(ctx context.Context, page, count int) ([]VideoDetail, error) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 {
		count = 20
	}
	if count > 100 {
		count = 100
	}
	data, err := c.Get(ctx, "/x/web-interface/popular", map[string]string{
		"pn": strconv.Itoa(page),
		"ps": strconv.Itoa(count),
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		List []VideoDetail `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析热门视频失败: %v", err).Wrap(err)
	}
	return payload.List, nil
}

// rankLegacyItem is the shape returned by /x/web-interface/ranking, which is
// still the endpoint that supports 3-day and 7-day periods.
type rankLegacyItem struct {
	AID         flexInt64  `json:"aid"`
	BVID        string     `json:"bvid"`
	Title       string     `json:"title"`
	Author      string     `json:"author"`
	Pic         string     `json:"pic"`
	Duration    flexString `json:"duration"`
	Play        flexInt64  `json:"play"`
	VideoReview flexInt64  `json:"video_review"`
	Coins       flexInt64  `json:"coins"`
	Pts         flexInt64  `json:"pts"`
	Mid         flexInt64  `json:"mid"`
}

func (r rankLegacyItem) detail() VideoDetail {
	return VideoDetail{
		BVID:     r.BVID,
		AID:      r.AID.Int64(),
		Title:    r.Title,
		Pic:      r.Pic,
		Duration: parseClockDuration(string(r.Duration)),
		Owner:    Owner{Mid: r.Mid.Int64(), Name: r.Author},
		Stat: Stat{
			View:    r.Play.Int64(),
			Danmaku: r.VideoReview.Int64(),
			Coin:    r.Coins.Int64(),
		},
		Score: float64(r.Pts.Int64()),
	}
}

// RankVideos fetches the site-wide ranking for the last 3 or 7 days. The
// legacy endpoint carries the day period; ranking/v2 is used as a fallback if
// the legacy endpoint is unavailable.
func (c *Client) RankVideos(ctx context.Context, rid int64, day, count int) ([]VideoDetail, error) {
	if day != 7 {
		day = 3
	}
	if count <= 0 {
		count = 20
	}
	if count > 100 {
		count = 100
	}

	if rid < 0 {
		rid = 0
	}
	data, legacyErr := c.Get(ctx, "/x/web-interface/ranking", map[string]string{
		"rid": strconv.FormatInt(rid, 10),
		"day": strconv.Itoa(day),
	})
	if legacyErr == nil {
		var payload struct {
			List []rankLegacyItem `json:"list"`
		}
		if err := json.Unmarshal(data, &payload); err == nil && len(payload.List) > 0 {
			out := make([]VideoDetail, 0, len(payload.List))
			for _, item := range payload.List {
				out = append(out, item.detail())
				if len(out) >= count {
					break
				}
			}
			return out, nil
		}
		c.logf("旧版排行榜返回异常，尝试 ranking/v2")
	} else {
		c.logf("旧版排行榜请求失败，尝试 ranking/v2: %v", legacyErr)
	}

	data, err := c.Get(ctx, "/x/web-interface/ranking/v2", map[string]string{
		"rid":  strconv.FormatInt(rid, 10),
		"type": "all",
	})
	if err != nil {
		if legacyErr != nil {
			return nil, legacyErr
		}
		return nil, err
	}
	var payload struct {
		List []struct {
			AID      flexInt64   `json:"aid"`
			BVID     string      `json:"bvid"`
			CID      flexInt64   `json:"cid"`
			Title    string      `json:"title"`
			Desc     string      `json:"desc"`
			Duration flexInt64   `json:"duration"`
			Pubdate  flexInt64   `json:"pubdate"`
			Owner    Owner       `json:"owner"`
			Stat     Stat        `json:"stat"`
			Score    flexFloat64 `json:"score"`
		} `json:"list"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析排行榜失败: %v", err).Wrap(err)
	}
	out := make([]VideoDetail, 0, len(payload.List))
	for _, item := range payload.List {
		out = append(out, VideoDetail{
			BVID:     item.BVID,
			AID:      item.AID.Int64(),
			CID:      item.CID.Int64(),
			Title:    item.Title,
			Desc:     item.Desc,
			Duration: int(item.Duration),
			Pubdate:  item.Pubdate.Int64(),
			Owner:    item.Owner,
			Stat:     item.Stat,
			Score:    float64(item.Score),
		})
		if len(out) >= count {
			break
		}
	}
	return out, nil
}
