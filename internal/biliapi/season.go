package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
)

// Season fetches a UGC season's metadata and archives. max<=0 means all.
func (c *Client) Season(ctx context.Context, mid, seasonID int64, max int) (*SeasonInfo, []UserVideo, error) {
	if mid <= 0 {
		return nil, nil, NewError(KindInvalidInput, "无效的 UP 主 UID: %d", mid)
	}
	if seasonID <= 0 {
		return nil, nil, NewError(KindInvalidInput, "无效的合集 ID: %d", seasonID)
	}
	ps := 30
	if max > 0 && max < ps {
		ps = max
	}
	var info *SeasonInfo
	out := make([]UserVideo, 0, ps)
	for page := 1; page <= 200; page++ {
		data, err := c.Get(ctx, "/x/polymer/web-space/seasons_archives_list", map[string]string{
			"mid":       strconv.FormatInt(mid, 10),
			"season_id": strconv.FormatInt(seasonID, 10),
			"page_num":  strconv.Itoa(page),
			"page_size": strconv.Itoa(ps),
		})
		if err != nil {
			return nil, nil, err
		}
		var payload struct {
			Meta struct {
				Mid         flexInt64 `json:"mid"`
				SeasonID    flexInt64 `json:"season_id"`
				Title       string    `json:"title"`
				Name        string    `json:"name"`
				Cover       string    `json:"cover"`
				Description string    `json:"description"`
				Total       flexInt64 `json:"total"`
			} `json:"meta"`
			Archives []struct {
				AID      flexInt64 `json:"aid"`
				BVID     string    `json:"bvid"`
				Title    string    `json:"title"`
				Desc     string    `json:"desc"`
				Pic      string    `json:"pic"`
				Duration flexInt64 `json:"duration"`
				Pubdate  flexInt64 `json:"pubdate"`
				Stat     struct {
					View flexInt64 `json:"view"`
				} `json:"stat"`
			} `json:"archives"`
			Page struct {
				Total flexInt64 `json:"total"`
			} `json:"page"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, nil, NewError(KindUpstream, "解析合集列表失败: %v", err).Wrap(err)
		}
		if info == nil {
			info = &SeasonInfo{
				ID: seasonID, Mid: mid, Title: payload.Meta.Title, Name: payload.Meta.Name,
				Cover: payload.Meta.Cover, Description: payload.Meta.Description,
				Total: int(payload.Meta.Total),
			}
			if info.Title == "" {
				info.Title = info.Name
			}
			if info.Mid == 0 {
				info.Mid = payload.Meta.Mid.Int64()
			}
			if info.Total == 0 {
				info.Total = int(payload.Page.Total)
			}
		}
		if len(payload.Archives) == 0 {
			break
		}
		for _, a := range payload.Archives {
			out = append(out, UserVideo{
				BVID: a.BVID, AID: a.AID.Int64(), Title: a.Title, Duration: int(a.Duration),
				Created: a.Pubdate.Int64(), Play: a.Stat.View.Int64(), Pic: a.Pic, Desc: a.Desc,
			})
			if max > 0 && len(out) >= max {
				return info, out, nil
			}
		}
		if len(payload.Archives) < ps {
			break
		}
	}
	if info == nil {
		return nil, nil, NewError(KindNotFound, "未找到合集: %d", seasonID)
	}
	if info.Title == "" {
		info.Title = "合集 " + strconv.FormatInt(seasonID, 10)
	}
	return info, out, nil
}
