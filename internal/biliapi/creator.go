package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// CreatorStats fetches the creator-center overview counters.
func (c *Client) CreatorStats(ctx context.Context) (*CreatorStats, error) {
	data, err := c.GetURL(ctx, c.memberURL+"/x/web/index/stat", nil, requestMeta{
		Referer: "https://member.bilibili.com/",
	})
	if err != nil {
		return nil, err
	}
	var raw struct {
		IncCoin    flexInt64 `json:"inc_coin"`
		IncElec    flexInt64 `json:"inc_elec"`
		IncFav     flexInt64 `json:"inc_fav"`
		IncLike    flexInt64 `json:"inc_like"`
		IncShare   flexInt64 `json:"inc_share"`
		IncClick   flexInt64 `json:"incr_click"`
		IncDM      flexInt64 `json:"incr_dm"`
		IncFans    flexInt64 `json:"incr_fans"`
		IncReply   flexInt64 `json:"incr_reply"`
		TotalClick flexInt64 `json:"total_click"`
		TotalCoin  flexInt64 `json:"total_coin"`
		TotalDM    flexInt64 `json:"total_dm"`
		TotalElec  flexInt64 `json:"total_elec"`
		TotalFans  flexInt64 `json:"total_fans"`
		TotalFav   flexInt64 `json:"total_fav"`
		TotalLike  flexInt64 `json:"total_like"`
		TotalReply flexInt64 `json:"total_reply"`
		TotalShare flexInt64 `json:"total_share"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析创作中心数据失败: %v", err).Wrap(err)
	}
	return &CreatorStats{
		TotalClick: raw.TotalClick.Int64(),
		TotalFans:  raw.TotalFans.Int64(),
		TotalLike:  raw.TotalLike.Int64(),
		TotalCoin:  raw.TotalCoin.Int64(),
		TotalFav:   raw.TotalFav.Int64(),
		TotalShare: raw.TotalShare.Int64(),
		TotalReply: raw.TotalReply.Int64(),
		TotalDM:    raw.TotalDM.Int64(),
		TotalElec:  raw.TotalElec.Int64(),
		IncClick:   raw.IncClick.Int64(),
		IncFans:    raw.IncFans.Int64(),
		IncLike:    raw.IncLike.Int64(),
		IncCoin:    raw.IncCoin.Int64(),
		IncFav:     raw.IncFav.Int64(),
		IncShare:   raw.IncShare.Int64(),
		IncReply:   raw.IncReply.Int64(),
		IncDM:      raw.IncDM.Int64(),
		IncElec:    raw.IncElec.Int64(),
	}, nil
}

// CreatorVideos fetches one page of the creator's submissions, including
// review state and per-video counters.
func (c *Client) CreatorVideos(ctx context.Context, page, count int) (*CreatorVideoPage, error) {
	if page <= 0 {
		page = 1
	}
	if count <= 0 {
		count = 20
	}
	if count > 100 {
		count = 100
	}
	data, err := c.GetURL(ctx, c.memberURL+"/x2/creative/web/archives/sp", map[string]string{
		"pn": strconv.Itoa(page),
		"ps": strconv.Itoa(count),
	}, requestMeta{Referer: "https://member.bilibili.com/"})
	if err != nil {
		return nil, err
	}
	type archive struct {
		AID           flexInt64 `json:"aid"`
		BVID          string    `json:"bvid"`
		Title         string    `json:"title"`
		State         flexInt64 `json:"state"`
		StateDesc     string    `json:"state_desc"`
		Duration      flexInt64 `json:"duration"`
		Pubdate       flexInt64 `json:"pubdate"`
		Cover         string    `json:"cover"`
		Cover43       string    `json:"cover43"`
		Tag           string    `json:"tag"`
		Desc          string    `json:"desc"`
		Copyright     flexInt64 `json:"copyright"`
		NoReprint     flexInt64 `json:"no_reprint"`
		DescFormatID  flexInt64 `json:"desc_format_id"`
		Dynamic       string    `json:"dynamic"`
		Interactive   flexInt64 `json:"interactive"`
		NoPublic      flexInt64 `json:"no_public"`
		IsOnlySelf    flexInt64 `json:"is_only_self"`
		HumanType2    flexInt64 `json:"human_type2"`
		Recreate      flexInt64 `json:"recreate"`
		IsDolby       flexInt64 `json:"is_dolby"`
		LosslessMusic flexInt64 `json:"lossless_music"`
	}
	var payload struct {
		ArcAudits []struct {
			Archive      archive `json:"Archive"`
			ArchiveLower archive `json:"archive"`
			Stat         struct {
				View    flexInt64 `json:"view"`
				Like    flexInt64 `json:"like"`
				Coin    flexInt64 `json:"coin"`
				Fav     flexInt64 `json:"fav"`
				Share   flexInt64 `json:"share"`
				Reply   flexInt64 `json:"reply"`
				Danmaku flexInt64 `json:"danmaku"`
			} `json:"stat"`
		} `json:"arc_audits"`
		Page struct {
			Total flexInt64 `json:"total"`
			Count flexInt64 `json:"count"`
		} `json:"page"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析稿件列表失败: %v", err).Wrap(err)
	}
	out := &CreatorVideoPage{Items: make([]CreatorVideo, 0, len(payload.ArcAudits)), Total: payload.Page.Total.Int64()}
	for _, item := range payload.ArcAudits {
		a := item.Archive
		if a.BVID == "" && a.AID.Int64() == 0 {
			a = item.ArchiveLower
		}
		out.Items = append(out.Items, CreatorVideo{
			AID:           a.AID.Int64(),
			BVID:          a.BVID,
			Title:         a.Title,
			State:         int(a.State),
			StateDesc:     a.StateDesc,
			Duration:      int(a.Duration),
			Pubdate:       a.Pubdate.Int64(),
			Play:          item.Stat.View.Int64(),
			Like:          item.Stat.Like.Int64(),
			Coin:          item.Stat.Coin.Int64(),
			Favorite:      item.Stat.Fav.Int64(),
			Share:         item.Stat.Share.Int64(),
			Reply:         item.Stat.Reply.Int64(),
			Danmaku:       item.Stat.Danmaku.Int64(),
			Tag:           a.Tag,
			Desc:          a.Desc,
			Copyright:     int(a.Copyright),
			NoReprint:     int(a.NoReprint),
			DescFormatID:  int(a.DescFormatID),
			Dynamic:       a.Dynamic,
			Interactive:   int(a.Interactive),
			NoPublic:      int(a.NoPublic),
			IsOnlySelf:    int(a.IsOnlySelf),
			Cover:         a.Cover,
			Cover43:       a.Cover43,
			HumanType2:    a.HumanType2.Int64(),
			Recreate:      int(a.Recreate),
			IsDolby:       int(a.IsDolby),
			LosslessMusic: int(a.LosslessMusic),
		})
	}
	if out.Total == 0 {
		out.Total = int64(len(out.Items))
	}
	return out, nil
}

// CreatorArchive finds one submission in the creator center list.
func (c *Client) CreatorArchive(ctx context.Context, aid int64) (*CreatorVideo, error) {
	if aid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	for page := 1; page <= 10; page++ {
		result, err := c.CreatorVideos(ctx, page, 100)
		if err != nil {
			return nil, err
		}
		for i := range result.Items {
			if result.Items[i].AID == aid {
				return &result.Items[i], nil
			}
		}
		if len(result.Items) < 100 {
			break
		}
	}
	return nil, NewError(KindNotFound, "创作中心未找到稿件: %d", aid)
}

// CreatorVideoParts fetches the part list (cid/title) for editing.
func (c *Client) CreatorVideoParts(ctx context.Context, aid int64) ([]CreatorVideoPart, error) {
	if aid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	data, err := c.GetURL(ctx, c.memberURL+"/x/web/archive/videos", map[string]string{
		"aid": strconv.FormatInt(aid, 10),
	}, requestMeta{Referer: "https://member.bilibili.com/"})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Videos []struct {
			CID      flexInt64 `json:"cid"`
			Index    flexInt64 `json:"index"`
			Title    string    `json:"title"`
			Duration flexInt64 `json:"duration"`
		} `json:"videos"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析稿件分P失败: %v", err).Wrap(err)
	}
	out := make([]CreatorVideoPart, 0, len(payload.Videos))
	for _, v := range payload.Videos {
		out = append(out, CreatorVideoPart{
			CID: v.CID.Int64(), Index: int(v.Index), Title: v.Title, Duration: int(v.Duration),
		})
	}
	return out, nil
}

// EditCreatorVideo submits an edit payload (aid and csrf are added here).
func (c *Client) EditCreatorVideo(ctx context.Context, payload map[string]any) (int64, string, error) {
	if payload == nil {
		return 0, "", NewError(KindInvalidInput, "编辑内容不能为空")
	}
	aid, _ := toInt64(payload["aid"])
	if aid <= 0 {
		return 0, "", NewError(KindInvalidInput, "编辑内容缺少有效 aid")
	}
	csrf, err := c.csrf()
	if err != nil {
		return 0, "", err
	}
	payload["csrf"] = csrf
	url := c.memberURL + "/x/vu/web/edit?t=" + strconv.FormatInt(time.Now().UnixMilli(), 10) +
		"&csrf=" + EncodeURIComponent(csrf)
	data, err := c.PostJSONURL(ctx, url, payload, requestMeta{
		Referer: "https://member.bilibili.com/",
		Origin:  "https://member.bilibili.com",
	})
	if err != nil {
		return 0, "", err
	}
	var result struct {
		AID  flexInt64 `json:"aid"`
		BVID string    `json:"bvid"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return 0, "", NewError(KindUpstream, "解析编辑结果失败: %v", err).Wrap(err)
	}
	return result.AID.Int64(), result.BVID, nil
}

// DeleteCreatorVideo deletes one submission.
func (c *Client) DeleteCreatorVideo(ctx context.Context, aid int64) error {
	if aid <= 0 {
		return NewError(KindInvalidInput, "无效的稿件 aid: %d", aid)
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostFormURL(ctx, c.memberURL+"/x/web/archive/delete", map[string]string{
		"aid":  strconv.FormatInt(aid, 10),
		"csrf": csrf,
	}, requestMeta{Referer: "https://member.bilibili.com/", Origin: "https://member.bilibili.com"})
	return err
}

func toInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}
