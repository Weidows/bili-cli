package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// TopZones lists the legacy top-level video zones used by newlist/ranking.
var TopZones = []Zone{
	{ID: 1, Name: "动画", Slug: "douga"},
	{ID: 13, Name: "番剧", Slug: "anime"},
	{ID: 167, Name: "国创", Slug: "guochuang"},
	{ID: 3, Name: "音乐", Slug: "music"},
	{ID: 129, Name: "舞蹈", Slug: "dance"},
	{ID: 4, Name: "游戏", Slug: "game"},
	{ID: 36, Name: "知识", Slug: "knowledge"},
	{ID: 188, Name: "科技", Slug: "tech"},
	{ID: 234, Name: "运动", Slug: "sports"},
	{ID: 223, Name: "汽车", Slug: "car"},
	{ID: 160, Name: "生活", Slug: "life"},
	{ID: 211, Name: "美食", Slug: "food"},
	{ID: 217, Name: "动物圈", Slug: "animal"},
	{ID: 119, Name: "鬼畜", Slug: "kichiku"},
	{ID: 155, Name: "时尚", Slug: "fashion"},
	{ID: 202, Name: "资讯", Slug: "information"},
	{ID: 5, Name: "娱乐", Slug: "ent"},
	{ID: 181, Name: "影视", Slug: "cinephile"},
	{ID: 177, Name: "纪录片", Slug: "documentary"},
	{ID: 23, Name: "电影", Slug: "movie"},
	{ID: 11, Name: "电视剧", Slug: "tv"},
}

// ResolveZone accepts a numeric tid, a zone name, or a slug. "0"/"all" means
// the site-wide ranking.
func ResolveZone(raw string) (Zone, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" || strings.EqualFold(raw, "all") || raw == "全站" {
		return Zone{ID: 0, Name: "全站"}, true
	}
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		for _, z := range TopZones {
			if z.ID == id {
				return z, true
			}
		}
		return Zone{ID: id, Name: "分区 " + raw}, true
	}
	for _, z := range TopZones {
		if z.Name == raw || strings.EqualFold(z.Slug, raw) {
			return z, true
		}
	}
	return Zone{}, false
}

// ZoneVideos fetches the newest videos in a zone via newlist.
func (c *Client) ZoneVideos(ctx context.Context, rid int64, page, count int) ([]VideoDetail, error) {
	if rid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的分区 ID: %d", rid)
	}
	if page <= 0 {
		page = 1
	}
	if count <= 0 {
		count = 20
	}
	if count > 50 {
		count = 50
	}
	data, err := c.Get(ctx, "/x/web-interface/newlist", map[string]string{
		"rid": strconv.FormatInt(rid, 10),
		"pn":  strconv.Itoa(page),
		"ps":  strconv.Itoa(count),
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Archives []VideoDetail `json:"archives"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析分区视频失败: %v", err).Wrap(err)
	}
	return payload.Archives, nil
}
