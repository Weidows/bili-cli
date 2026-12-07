package cli

import (
	"strconv"

	"github.com/weidows/bili-cli/internal/biliapi"
)

type vipPayload struct {
	Status int    `json:"status" yaml:"status"`
	Type   int    `json:"type" yaml:"type"`
	Label  string `json:"label" yaml:"label"`
}

type userPayload struct {
	ID       string     `json:"id" yaml:"id"`
	Name     string     `json:"name" yaml:"name"`
	Username string     `json:"username" yaml:"username"`
	Level    int        `json:"level" yaml:"level"`
	Coins    int        `json:"coins" yaml:"coins"`
	Sign     string     `json:"sign" yaml:"sign"`
	VIP      vipPayload `json:"vip" yaml:"vip"`
}

type relationPayload struct {
	Following int64 `json:"following" yaml:"following"`
	Follower  int64 `json:"follower" yaml:"follower"`
}

type ownerPayload struct {
	ID   string `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
}

type statsPayload struct {
	View     int64 `json:"view" yaml:"view"`
	Danmaku  int64 `json:"danmaku" yaml:"danmaku"`
	Like     int64 `json:"like" yaml:"like"`
	Coin     int64 `json:"coin" yaml:"coin"`
	Favorite int64 `json:"favorite" yaml:"favorite"`
	Share    int64 `json:"share" yaml:"share"`
}

type categoryPayload struct {
	ID     int64  `json:"id" yaml:"id"`
	Name   string `json:"name" yaml:"name"`
	V2ID   int64  `json:"v2_id" yaml:"v2_id"`
	V2Name string `json:"v2_name" yaml:"v2_name"`
}

type videoTagPayload struct {
	ID   int64  `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
	Type string `json:"type" yaml:"type"`
	URL  string `json:"url" yaml:"url"`
}

type videoSummary struct {
	ID              string          `json:"id" yaml:"id"`
	BVID            string          `json:"bvid" yaml:"bvid"`
	AID             int64           `json:"aid" yaml:"aid"`
	Title           string          `json:"title" yaml:"title"`
	Description     string          `json:"description" yaml:"description"`
	DurationSeconds int             `json:"duration_seconds" yaml:"duration_seconds"`
	Duration        string          `json:"duration" yaml:"duration"`
	URL             string          `json:"url" yaml:"url"`
	Owner           ownerPayload    `json:"owner" yaml:"owner"`
	Stats           statsPayload    `json:"stats" yaml:"stats"`
	Category        categoryPayload `json:"category" yaml:"category"`
}

type subtitleItemPayload struct {
	From    float64 `json:"from" yaml:"from"`
	To      float64 `json:"to" yaml:"to"`
	Content string  `json:"content" yaml:"content"`
}

type subtitlePayload struct {
	Available bool                  `json:"available" yaml:"available"`
	Format    string                `json:"format" yaml:"format"`
	Text      string                `json:"text" yaml:"text"`
	Items     []subtitleItemPayload `json:"items" yaml:"items"`
}

type commentPayload struct {
	ID         string       `json:"id" yaml:"id"`
	Author     ownerPayload `json:"author" yaml:"author"`
	Message    string       `json:"message" yaml:"message"`
	Like       int64        `json:"like" yaml:"like"`
	ReplyCount int64        `json:"reply_count" yaml:"reply_count"`
}

type warningPayload struct {
	Code    string `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
}

type videoCommandPayload struct {
	Video     videoSummary      `json:"video" yaml:"video"`
	Tags      []videoTagPayload `json:"tags" yaml:"tags"`
	Subtitle  subtitlePayload   `json:"subtitle" yaml:"subtitle"`
	AISummary string            `json:"ai_summary" yaml:"ai_summary"`
	Comments  []commentPayload  `json:"comments" yaml:"comments"`
	Related   []videoSummary    `json:"related" yaml:"related"`
	Warnings  []warningPayload  `json:"warnings" yaml:"warnings"`
}

type searchUserPayload struct {
	ID     string `json:"id" yaml:"id"`
	Name   string `json:"name" yaml:"name"`
	Sign   string `json:"sign" yaml:"sign"`
	Fans   int64  `json:"fans" yaml:"fans"`
	Videos int64  `json:"videos" yaml:"videos"`
}

type searchVideoPayload struct {
	ID       string `json:"id" yaml:"id"`
	BVID     string `json:"bvid" yaml:"bvid"`
	Title    string `json:"title" yaml:"title"`
	Author   string `json:"author" yaml:"author"`
	Play     int64  `json:"play" yaml:"play"`
	Duration string `json:"duration" yaml:"duration"`
}

type favoriteFolderPayload struct {
	ID         int64  `json:"id" yaml:"id"`
	Title      string `json:"title" yaml:"title"`
	MediaCount int    `json:"media_count" yaml:"media_count"`
	Privacy    int    `json:"privacy" yaml:"privacy"`
	Default    bool   `json:"default" yaml:"default"`
}

type favoriteMediaPayload struct {
	ID              string       `json:"id" yaml:"id"`
	AID             int64        `json:"aid" yaml:"aid"`
	BVID            string       `json:"bvid" yaml:"bvid"`
	Title           string       `json:"title" yaml:"title"`
	DurationSeconds int          `json:"duration_seconds" yaml:"duration_seconds"`
	Duration        string       `json:"duration" yaml:"duration"`
	Play            int64        `json:"play" yaml:"play"`
	Invalid         bool         `json:"invalid" yaml:"invalid"`
	FavTime         string       `json:"fav_time" yaml:"fav_time"`
	Upper           ownerPayload `json:"upper" yaml:"upper"`
}

type favoriteFolderInfoPayload struct {
	ID         int64  `json:"id" yaml:"id"`
	FID        int64  `json:"fid" yaml:"fid"`
	Mid        int64  `json:"mid" yaml:"mid"`
	Title      string `json:"title" yaml:"title"`
	Cover      string `json:"cover" yaml:"cover"`
	Intro      string `json:"intro" yaml:"intro"`
	Privacy    int    `json:"privacy" yaml:"privacy"`
	Default    bool   `json:"default" yaml:"default"`
	MediaCount int    `json:"media_count" yaml:"media_count"`
	UpperName  string `json:"upper_name" yaml:"upper_name"`
	CTime      string `json:"ctime" yaml:"ctime"`
	MTime      string `json:"mtime" yaml:"mtime"`
	Collect    int64  `json:"collect" yaml:"collect"`
	Play       int64  `json:"play" yaml:"play"`
	ThumbUp    int64  `json:"thumb_up" yaml:"thumb_up"`
	Share      int64  `json:"share" yaml:"share"`
}

type collectedFolderPayload struct {
	ID         int64  `json:"id" yaml:"id"`
	Title      string `json:"title" yaml:"title"`
	Cover      string `json:"cover" yaml:"cover"`
	Intro      string `json:"intro" yaml:"intro"`
	UpperName  string `json:"upper_name" yaml:"upper_name"`
	MediaCount int    `json:"media_count" yaml:"media_count"`
	Privacy    int    `json:"privacy" yaml:"privacy"`
}

type favoriteResourcePayload struct {
	ID   int64  `json:"id" yaml:"id"`
	Type int    `json:"type" yaml:"type"`
	BVID string `json:"bvid" yaml:"bvid"`
}

type followingUserPayload struct {
	ID   string `json:"id" yaml:"id"`
	Name string `json:"name" yaml:"name"`
	Sign string `json:"sign" yaml:"sign"`
}

type historyItemPayload struct {
	ID       string `json:"id" yaml:"id"`
	BVID     string `json:"bvid" yaml:"bvid"`
	Title    string `json:"title" yaml:"title"`
	Author   string `json:"author" yaml:"author"`
	ViewedAt string `json:"viewed_at" yaml:"viewed_at"`
}

type watchLaterItemPayload struct {
	ID              string `json:"id" yaml:"id"`
	BVID            string `json:"bvid" yaml:"bvid"`
	Title           string `json:"title" yaml:"title"`
	Author          string `json:"author" yaml:"author"`
	DurationSeconds int    `json:"duration_seconds" yaml:"duration_seconds"`
	Duration        string `json:"duration" yaml:"duration"`
}

type dynamicStatsPayload struct {
	Comment int64 `json:"comment" yaml:"comment"`
	Like    int64 `json:"like" yaml:"like"`
}

type dynamicPayload struct {
	ID             string              `json:"id" yaml:"id"`
	Author         ownerPayload        `json:"author" yaml:"author"`
	PublishedAt    string              `json:"published_at" yaml:"published_at"`
	PublishedLabel string              `json:"published_label" yaml:"published_label"`
	Title          string              `json:"title" yaml:"title"`
	Text           string              `json:"text" yaml:"text"`
	Type           string              `json:"type" yaml:"type"`
	Stats          dynamicStatsPayload `json:"stats" yaml:"stats"`
}

func vipOf(status, vipType int) vipPayload {
	label := ""
	if status == 1 {
		if vipType == 2 {
			label = "大会员"
		} else {
			label = "小会员"
		}
	}
	return vipPayload{Status: status, Type: vipType, Label: label}
}

func normalizeUser(u *biliapi.UserInfo) userPayload {
	if u == nil {
		return userPayload{}
	}
	return userPayload{
		ID:       strconv.FormatInt(u.Mid, 10),
		Name:     u.Name,
		Username: u.Name,
		Level:    u.Level,
		Coins:    u.Coins,
		Sign:     u.Sign,
		VIP:      vipOf(u.VipStatus, u.VipType),
	}
}

func normalizeNav(nav *biliapi.NavData) userPayload {
	if nav == nil {
		return userPayload{}
	}
	return userPayload{
		ID:       strconv.FormatInt(nav.Mid, 10),
		Name:     nav.Name,
		Username: nav.Name,
		Level:    nav.Level,
		Coins:    nav.Coins,
		VIP:      vipOf(nav.VipStatus, nav.VipType),
	}
}

func normalizeRelation(rel *biliapi.RelationStat) relationPayload {
	if rel == nil {
		return relationPayload{}
	}
	return relationPayload{Following: rel.Following, Follower: rel.Follower}
}

func normalizeVideo(v biliapi.VideoDetail) videoSummary {
	id := v.BVID
	if id == "" && v.AID != 0 {
		id = strconv.FormatInt(v.AID, 10)
	}
	url := ""
	if v.BVID != "" {
		url = "https://www.bilibili.com/video/" + v.BVID
	}
	return videoSummary{
		ID:              id,
		BVID:            v.BVID,
		AID:             v.AID,
		Title:           stripHTML(v.Title),
		Description:     v.Desc,
		DurationSeconds: v.Duration,
		Duration:        formatDuration(v.Duration),
		URL:             url,
		Owner: ownerPayload{
			ID:   strconv.FormatInt(v.Owner.Mid, 10),
			Name: v.Owner.Name,
		},
		Stats: statsPayload{
			View:     v.Stat.View,
			Danmaku:  v.Stat.Danmaku,
			Like:     v.Stat.Like,
			Coin:     v.Stat.Coin,
			Favorite: v.Stat.Favorite,
			Share:    v.Stat.Share,
		},
		Category: categoryPayload{
			ID:     v.TID,
			Name:   v.TName,
			V2ID:   v.TIDV2,
			V2Name: v.TNameV2,
		},
	}
}

func normalizeUserVideo(v biliapi.UserVideo) videoSummary {
	name := v.Author
	return videoSummary{
		ID:              v.BVID,
		BVID:            v.BVID,
		AID:             v.AID,
		Title:           stripHTML(v.Title),
		Description:     v.Desc,
		DurationSeconds: v.Duration,
		Duration:        formatDuration(v.Duration),
		URL:             "https://www.bilibili.com/video/" + v.BVID,
		Owner:           ownerPayload{ID: idString(v.AuthorID), Name: name},
		Stats:           statsPayload{View: v.Play},
	}
}

func idString(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func normalizeSearchUser(u biliapi.SearchUser) searchUserPayload {
	return searchUserPayload{
		ID:     strconv.FormatInt(u.Mid, 10),
		Name:   u.Name,
		Sign:   u.Sign,
		Fans:   u.Fans,
		Videos: u.Videos,
	}
}

func normalizeSearchVideo(v biliapi.SearchVideo) searchVideoPayload {
	return searchVideoPayload{
		ID:       v.BVID,
		BVID:     v.BVID,
		Title:    stripHTML(v.Title),
		Author:   v.Author,
		Play:     v.Play,
		Duration: v.Duration,
	}
}

func normalizeFavoriteFolder(f biliapi.FavoriteFolder) favoriteFolderPayload {
	return favoriteFolderPayload{
		ID: f.ID, Title: f.Title, MediaCount: f.MediaCount, Privacy: f.Privacy, Default: f.Default,
	}
}

func normalizeFavoriteMedia(m biliapi.FavoriteMedia) favoriteMediaPayload {
	id := m.BVID
	if id == "" && m.AID > 0 {
		id = strconv.FormatInt(m.AID, 10)
	}
	if id == "" {
		id = m.Title
	}
	return favoriteMediaPayload{
		ID:              id,
		AID:             m.AID,
		BVID:            m.BVID,
		Title:           m.Title,
		DurationSeconds: m.Duration,
		Duration:        formatDuration(m.Duration),
		Play:            m.Play,
		Invalid:         m.Invalid,
		FavTime:         formatISOTimestamp(m.FavTime),
		Upper:           ownerPayload{Name: m.Upper},
	}
}

func normalizeFollowingUser(u biliapi.FollowingUser) followingUserPayload {
	return followingUserPayload{ID: strconv.FormatInt(u.Mid, 10), Name: u.Name, Sign: u.Sign}
}

func normalizeHistoryItem(h biliapi.HistoryItem) historyItemPayload {
	id := h.BVID
	if id == "" && h.OID != 0 {
		id = strconv.FormatInt(h.OID, 10)
	}
	viewed := formatISOTimestamp(h.ViewAt)
	return historyItemPayload{ID: id, BVID: h.BVID, Title: h.Title, Author: h.Author, ViewedAt: viewed}
}

func normalizeWatchLater(w biliapi.WatchLaterItem) watchLaterItemPayload {
	return watchLaterItemPayload{
		ID:              w.BVID,
		BVID:            w.BVID,
		Title:           w.Title,
		Author:          w.Author,
		DurationSeconds: w.Duration,
		Duration:        formatDuration(w.Duration),
	}
}

func normalizeDynamic(d biliapi.DynamicItem) dynamicPayload {
	published := formatISOTimestamp(d.PublishedAt)
	return dynamicPayload{
		ID:             d.ID,
		Author:         ownerPayload{Name: d.AuthorName},
		PublishedAt:    published,
		PublishedLabel: d.PublishedLabel,
		Title:          d.Title,
		Text:           d.Text,
		Type:           d.Type,
		Stats:          dynamicStatsPayload{Comment: d.Comment, Like: d.Like},
	}
}

func actionResult(action string, fields map[string]any) map[string]any {
	out := map[string]any{"success": true, "action": action}
	for k, v := range fields {
		out[k] = v
	}
	return out
}

func normalizeFavoriteFolderInfo(f *biliapi.FavoriteFolderInfo) favoriteFolderInfoPayload {
	return favoriteFolderInfoPayload{
		ID: f.ID, FID: f.FID, Mid: f.Mid, Title: f.Title, Cover: f.Cover, Intro: f.Intro,
		Privacy: f.Privacy, Default: f.Default, MediaCount: f.MediaCount, UpperName: f.UpperName,
		CTime: formatISOTimestamp(f.CTime), MTime: formatISOTimestamp(f.MTime),
		Collect: f.Collect, Play: f.Play, ThumbUp: f.ThumbUp, Share: f.Share,
	}
}

func normalizeCollectedFolder(f biliapi.CollectedFavoriteFolder) collectedFolderPayload {
	return collectedFolderPayload{
		ID: f.ID, Title: f.Title, Cover: f.Cover, Intro: f.Intro,
		UpperName: f.UpperName, MediaCount: f.MediaCount, Privacy: f.Privacy,
	}
}

func normalizeFavoriteResource(r biliapi.FavoriteResourceRef) favoriteResourcePayload {
	return favoriteResourcePayload{ID: r.ID, Type: r.Type, BVID: r.BVID}
}
