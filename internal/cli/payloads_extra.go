package cli

import (
	"fmt"

	"github.com/weidows/bili-cli/internal/biliapi"
)

type zonePayload struct {
	ID   int64  `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
	Slug string `json:"slug" yaml:"slug"`
}

func normalizeZone(z biliapi.Zone) zonePayload {
	return zonePayload{ID: z.ID, Name: z.Name, Slug: z.Slug}
}

func normalizeVideoTag(t biliapi.VideoTag) videoTagPayload {
	return videoTagPayload{ID: t.ID, Name: t.Name, Type: t.Type, URL: t.URL}
}

type danmakuItemPayload struct {
	Time       float64 `json:"time" yaml:"time"`
	TimeText   string  `json:"time_text" yaml:"time_text"`
	Mode       int     `json:"mode" yaml:"mode"`
	ModeText   string  `json:"mode_text" yaml:"mode_text"`
	FontSize   int     `json:"font_size" yaml:"font_size"`
	Color      int64   `json:"color" yaml:"color"`
	ColorHex   string  `json:"color_hex" yaml:"color_hex"`
	CTime      int64   `json:"ctime" yaml:"ctime"`
	AuthorHash string  `json:"author_hash" yaml:"author_hash"`
	ID         string  `json:"id" yaml:"id"`
	Text       string  `json:"text" yaml:"text"`
}

func normalizeDanmaku(d biliapi.Danmaku) danmakuItemPayload {
	return danmakuItemPayload{
		Time:       d.Time,
		TimeText:   formatDuration(int(d.Time)),
		Mode:       d.Mode,
		ModeText:   danmakuModeText(d.Mode),
		FontSize:   d.FontSize,
		Color:      d.Color,
		ColorHex:   fmt.Sprintf("#%06X", d.Color&0xFFFFFF),
		CTime:      d.CTime,
		AuthorHash: d.AuthorHash,
		ID:         d.ID,
		Text:       d.Text,
	}
}

func danmakuModeText(mode int) string {
	switch mode {
	case 1, 2, 3:
		return "滚动"
	case 4:
		return "底部"
	case 5:
		return "顶部"
	case 6:
		return "逆向"
	case 7:
		return "高级"
	case 8:
		return "代码"
	case 9:
		return "BAS"
	default:
		return "未知"
	}
}

type messageItemPayload struct {
	ID        int64        `json:"id" yaml:"id"`
	Type      string       `json:"type" yaml:"type"`
	Author    ownerPayload `json:"author" yaml:"author"`
	Title     string       `json:"title" yaml:"title"`
	Text      string       `json:"text" yaml:"text"`
	URI       string       `json:"uri" yaml:"uri"`
	Time      string       `json:"time" yaml:"time"`
	TimeLabel string       `json:"time_label" yaml:"time_label"`
	Business  string       `json:"business" yaml:"business"`
	SubjectID int64        `json:"subject_id" yaml:"subject_id"`
	RootID    int64        `json:"root_id" yaml:"root_id"`
	SourceID  int64        `json:"source_id" yaml:"source_id"`
	TargetID  int64        `json:"target_id" yaml:"target_id"`
	Count     int64        `json:"count" yaml:"count"`
}

func normalizeMessage(m biliapi.MessageItem) messageItemPayload {
	return messageItemPayload{
		ID:        m.ID,
		Type:      m.Type,
		Author:    ownerPayload{ID: idString(m.UserID), Name: m.UserName},
		Title:     m.Title,
		Text:      m.Text,
		URI:       m.URI,
		Time:      formatISOTimestamp(m.Time),
		TimeLabel: formatTimestamp(m.Time),
		Business:  m.Business,
		SubjectID: m.SubjectID,
		RootID:    m.RootID,
		SourceID:  m.SourceID,
		TargetID:  m.TargetID,
		Count:     m.Count,
	}
}

type unreadPayload struct {
	Reply     int64 `json:"reply" yaml:"reply"`
	At        int64 `json:"at" yaml:"at"`
	Like      int64 `json:"like" yaml:"like"`
	System    int64 `json:"system" yaml:"system"`
	UP        int64 `json:"up" yaml:"up"`
	Coin      int64 `json:"coin" yaml:"coin"`
	Danmaku   int64 `json:"danmaku" yaml:"danmaku"`
	Favorite  int64 `json:"favorite" yaml:"favorite"`
	RecvReply int64 `json:"recv_reply" yaml:"recv_reply"`
	RecvLike  int64 `json:"recv_like" yaml:"recv_like"`
}

func normalizeUnread(u *biliapi.UnreadCounts) unreadPayload {
	return unreadPayload{
		Reply: u.Reply, At: u.At, Like: u.Like, System: u.System, UP: u.UP,
		Coin: u.Coin, Danmaku: u.Danmaku, Favorite: u.Favorite,
		RecvReply: u.RecvReply, RecvLike: u.RecvLike,
	}
}

type creatorStatsPayload struct {
	TotalClick int64 `json:"total_click" yaml:"total_click"`
	TotalFans  int64 `json:"total_fans" yaml:"total_fans"`
	TotalLike  int64 `json:"total_like" yaml:"total_like"`
	TotalCoin  int64 `json:"total_coin" yaml:"total_coin"`
	TotalFav   int64 `json:"total_favorite" yaml:"total_favorite"`
	TotalShare int64 `json:"total_share" yaml:"total_share"`
	TotalReply int64 `json:"total_reply" yaml:"total_reply"`
	TotalDM    int64 `json:"total_danmaku" yaml:"total_danmaku"`
	TotalElec  int64 `json:"total_elec" yaml:"total_elec"`
	IncClick   int64 `json:"inc_click" yaml:"inc_click"`
	IncFans    int64 `json:"inc_fans" yaml:"inc_fans"`
	IncLike    int64 `json:"inc_like" yaml:"inc_like"`
	IncCoin    int64 `json:"inc_coin" yaml:"inc_coin"`
	IncFav     int64 `json:"inc_favorite" yaml:"inc_favorite"`
	IncShare   int64 `json:"inc_share" yaml:"inc_share"`
	IncReply   int64 `json:"inc_reply" yaml:"inc_reply"`
	IncDM      int64 `json:"inc_danmaku" yaml:"inc_danmaku"`
	IncElec    int64 `json:"inc_elec" yaml:"inc_elec"`
}

func normalizeCreatorStats(c *biliapi.CreatorStats) creatorStatsPayload {
	return creatorStatsPayload{
		TotalClick: c.TotalClick, TotalFans: c.TotalFans, TotalLike: c.TotalLike,
		TotalCoin: c.TotalCoin, TotalFav: c.TotalFav, TotalShare: c.TotalShare,
		TotalReply: c.TotalReply, TotalDM: c.TotalDM, TotalElec: c.TotalElec,
		IncClick: c.IncClick, IncFans: c.IncFans, IncLike: c.IncLike,
		IncCoin: c.IncCoin, IncFav: c.IncFav, IncShare: c.IncShare,
		IncReply: c.IncReply, IncDM: c.IncDM, IncElec: c.IncElec,
	}
}

type creatorVideoPayload struct {
	ID              string `json:"id" yaml:"id"`
	BVID            string `json:"bvid" yaml:"bvid"`
	AID             int64  `json:"aid" yaml:"aid"`
	Title           string `json:"title" yaml:"title"`
	State           int    `json:"state" yaml:"state"`
	StateDesc       string `json:"state_desc" yaml:"state_desc"`
	DurationSeconds int    `json:"duration_seconds" yaml:"duration_seconds"`
	Duration        string `json:"duration" yaml:"duration"`
	Pubdate         string `json:"pubdate" yaml:"pubdate"`
	Play            int64  `json:"play" yaml:"play"`
	Like            int64  `json:"like" yaml:"like"`
	Coin            int64  `json:"coin" yaml:"coin"`
	Favorite        int64  `json:"favorite" yaml:"favorite"`
	Share           int64  `json:"share" yaml:"share"`
	Reply           int64  `json:"reply" yaml:"reply"`
	Danmaku         int64  `json:"danmaku" yaml:"danmaku"`
	URL             string `json:"url" yaml:"url"`
}

func normalizeCreatorVideo(v biliapi.CreatorVideo) creatorVideoPayload {
	return creatorVideoPayload{
		ID: v.BVID, BVID: v.BVID, AID: v.AID, Title: stripHTML(v.Title),
		State: v.State, StateDesc: v.StateDesc,
		DurationSeconds: v.Duration, Duration: formatDuration(v.Duration),
		Pubdate: formatISOTimestamp(v.Pubdate),
		Play:    v.Play, Like: v.Like, Coin: v.Coin, Favorite: v.Favorite,
		Share: v.Share, Reply: v.Reply, Danmaku: v.Danmaku,
		URL: "https://www.bilibili.com/video/" + v.BVID,
	}
}
