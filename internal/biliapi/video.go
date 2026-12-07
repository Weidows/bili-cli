package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	bvPattern  = regexp.MustCompile(`(?:^|[^0-9A-Za-z])[Bb][Vv]([0-9A-Za-z]{10})(?:$|[^0-9A-Za-z])`)
	aidPattern = regexp.MustCompile(`(?i)(?:^|[^0-9a-z])av([0-9]+)`)
)

// ExtractBVID finds a BV id inside a URL or free-form text.
func ExtractBVID(s string) (string, bool) {
	m := bvPattern.FindStringSubmatch(s)
	if len(m) != 2 {
		return "", false
	}
	return "BV" + m[1], true
}

// ExtractAID finds an av number inside a URL or free-form text.
func ExtractAID(s string) (int64, bool) {
	m := aidPattern.FindStringSubmatch(s)
	if len(m) != 2 {
		return 0, false
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ResolveVideo accepts a BV id, av id, full video URL or b23.tv short link and
// returns the canonical BV id.
func (c *Client) ResolveVideo(ctx context.Context, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", NewError(KindInvalidInput, "请提供 BV 号或视频链接")
	}
	if bvid, ok := ExtractBVID(input); ok {
		return bvid, nil
	}
	if aid, ok := ExtractAID(input); ok {
		detail, err := c.VideoInfo(ctx, "av"+strconv.FormatInt(aid, 10))
		if err != nil {
			return "", err
		}
		return detail.BVID, nil
	}
	if looksLikeURL(input) {
		bvid, err := c.resolveShortLink(ctx, input)
		if err != nil {
			return "", err
		}
		return bvid, nil
	}
	return "", NewError(KindInvalidInput, "无法提取 BV 号: %s（支持 BV 号、av 号、视频链接或 b23.tv 短链）", input)
}

func looksLikeURL(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.Contains(lower, "b23.tv") || strings.Contains(lower, "bilibili.com")
}

func (c *Client) resolveShortLink(ctx context.Context, raw string) (string, error) {
	u := raw
	if !strings.HasPrefix(strings.ToLower(u), "http") {
		u = "https://" + u
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", NewError(KindInvalidInput, "无效的视频链接: %v", err)
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		return "", NewError(KindNetwork, "解析视频短链失败: %v", err).Wrap(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	final := u
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	if bvid, ok := ExtractBVID(final); ok {
		return bvid, nil
	}
	if aid, ok := ExtractAID(final); ok {
		detail, err := c.VideoInfo(ctx, "av"+strconv.FormatInt(aid, 10))
		if err != nil {
			return "", err
		}
		return detail.BVID, nil
	}
	return "", NewError(KindInvalidInput, "短链未指向有效视频: %s", final)
}

// VideoInfo fetches video metadata by BV id or av number.
func (c *Client) VideoInfo(ctx context.Context, ref string) (*VideoDetail, error) {
	params := map[string]string{}
	if bvid, ok := ExtractBVID(ref); ok {
		params["bvid"] = bvid
	} else if aid, ok := ExtractAID(ref); ok {
		params["aid"] = strconv.FormatInt(aid, 10)
	} else {
		return nil, NewError(KindInvalidInput, "无效的视频标识: %s", ref)
	}
	data, err := c.Get(ctx, "/x/web-interface/view", params)
	if err != nil {
		return nil, err
	}
	var v VideoDetail
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, NewError(KindUpstream, "解析视频信息失败: %v", err).Wrap(err)
	}
	if v.BVID == "" {
		return nil, NewError(KindNotFound, "未找到视频: %s", ref)
	}
	if v.CID == 0 && len(v.Pages) > 0 {
		v.CID = v.Pages[0].CID
	}
	return &v, nil
}

// SubtitleTracks returns available subtitle tracks for a video part.
func (c *Client) SubtitleTracks(ctx context.Context, bvid string, cid int64) ([]SubtitleTrack, bool, error) {
	params := map[string]string{"bvid": bvid, "cid": strconv.FormatInt(cid, 10)}
	data, err := c.GetWBIWith(ctx, "/x/player/wbi/v2", params, requestMeta{
		Referer: fmt.Sprintf("https://www.bilibili.com/video/%s/", bvid),
	})
	if err != nil {
		return nil, false, err
	}
	var player struct {
		NeedLoginSubtitle bool `json:"need_login_subtitle"`
		Subtitle          struct {
			Subtitles []struct {
				Lan          string `json:"lan"`
				LanDoc       string `json:"lan_doc"`
				SubtitleURL  string `json:"subtitle_url"`
				SubtitleURL2 string `json:"subtitle_url_v2"`
			} `json:"subtitles"`
		} `json:"subtitle"`
	}
	if err := json.Unmarshal(data, &player); err != nil {
		return nil, false, NewError(KindUpstream, "解析字幕信息失败: %v", err).Wrap(err)
	}
	tracks := make([]SubtitleTrack, 0, len(player.Subtitle.Subtitles))
	for _, s := range player.Subtitle.Subtitles {
		u := firstNonEmpty(s.SubtitleURL, s.SubtitleURL2)
		if u == "" {
			continue
		}
		tracks = append(tracks, SubtitleTrack{Lan: s.Lan, Lang: s.LanDoc, URL: normalizeURL(u)})
	}
	sort.SliceStable(tracks, func(i, j int) bool {
		return subtitlePriority(tracks[i].Lan) < subtitlePriority(tracks[j].Lan)
	})
	return tracks, player.NeedLoginSubtitle, nil
}

func subtitlePriority(lan string) int {
	l := strings.ToLower(lan)
	switch {
	case l == "zh-cn" || l == "zh-hans":
		return 0
	case strings.HasPrefix(l, "zh"):
		return 1
	case strings.HasPrefix(l, "ai-zh"):
		return 2
	default:
		return 10
	}
}

func normalizeURL(u string) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}
	return u
}

// DownloadSubtitle fetches and parses a subtitle JSON file.
func (c *Client) DownloadSubtitle(ctx context.Context, rawURL string) ([]SubtitleItem, error) {
	u := normalizeURL(rawURL)
	if u == "" {
		return nil, NewError(KindNotFound, "字幕地址为空")
	}
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, NewError(KindInvalidInput, "字幕地址无效: %v", err)
		}
		req.Header.Set("User-Agent", c.ua)
		req.Header.Set("Referer", "https://www.bilibili.com/")
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = NewError(KindNetwork, "下载字幕失败: %v", err).Wrap(err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = NewError(KindNetwork, "读取字幕失败: %v", readErr).Wrap(readErr)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = NewError(KindNetwork, "下载字幕失败: HTTP %d", resp.StatusCode)
			continue
		}
		var payload struct {
			Body []SubtitleItem `json:"body"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, NewError(KindUpstream, "解析字幕失败: %v", err).Wrap(err)
		}
		return payload.Body, nil
	}
	if lastErr == nil {
		lastErr = NewError(KindNetwork, "下载字幕失败")
	}
	return nil, lastErr
}

// AIConclusion fetches the official AI summary for a video.
func (c *Client) AIConclusion(ctx context.Context, bvid string, cid int64, upMid int64) (*AIConclusion, error) {
	params := map[string]string{
		"bvid": bvid,
		"cid":  strconv.FormatInt(cid, 10),
	}
	if upMid > 0 {
		params["up_mid"] = strconv.FormatInt(upMid, 10)
	}
	data, err := c.GetWBIWith(ctx, "/x/web-interface/view/conclusion/get", params, requestMeta{
		Referer: fmt.Sprintf("https://www.bilibili.com/video/%s/", bvid),
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Summary     string `json:"summary"`
		ModelResult struct {
			Summary string `json:"summary"`
		} `json:"model_result"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析 AI 总结失败: %v", err).Wrap(err)
	}
	return &AIConclusion{Summary: firstNonEmpty(payload.ModelResult.Summary, payload.Summary)}, nil
}

// Comments fetches up to count top comments using the cursor-based WBI
// endpoint (the modern replacement for /x/v2/reply).
func (c *Client) Comments(ctx context.Context, aid, count int64) ([]Comment, error) {
	if count <= 0 {
		count = 20
	}
	if count > 100 {
		count = 100
	}
	pagination := `{"offset":""}`
	var out []Comment
	for page := 0; page < 5 && int64(len(out)) < count; page++ {
		params := map[string]string{
			"oid":            strconv.FormatInt(aid, 10),
			"type":           "1",
			"mode":           "3",
			"pagination_str": pagination,
			"plat":           "1",
			"seek_rpid":      "",
			"web_location":   "1315875",
		}
		data, err := c.GetWBIWith(ctx, "/x/v2/reply/wbi/main", params, requestMeta{
			Referer: fmt.Sprintf("https://www.bilibili.com/video/av%d/", aid),
		})
		if err != nil {
			return out, err
		}
		var payload struct {
			Replies []struct {
				Rpid    int64  `json:"rpid"`
				RpidStr string `json:"rpid_str"`
				Member  struct {
					Mid   string `json:"mid"`
					Uname string `json:"uname"`
				} `json:"member"`
				Content struct {
					Message string `json:"message"`
				} `json:"content"`
				Like   int64 `json:"like"`
				Rcount int64 `json:"rcount"`
			} `json:"replies"`
			Cursor struct {
				IsEnd           bool `json:"is_end"`
				PaginationReply struct {
					NextOffset string `json:"next_offset"`
				} `json:"pagination_reply"`
			} `json:"cursor"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			return out, NewError(KindUpstream, "解析评论失败: %v", err).Wrap(err)
		}
		for _, r := range payload.Replies {
			id := r.RpidStr
			if id == "" {
				id = strconv.FormatInt(r.Rpid, 10)
			}
			out = append(out, Comment{
				ID:         id,
				AuthorID:   r.Member.Mid,
				Author:     r.Member.Uname,
				Message:    r.Content.Message,
				Like:       r.Like,
				ReplyCount: r.Rcount,
			})
			if int64(len(out)) >= count {
				break
			}
		}
		next := strings.TrimSpace(strings.Trim(payload.Cursor.PaginationReply.NextOffset, `"`))
		if payload.Cursor.IsEnd || next == "" {
			break
		}
		if strings.HasPrefix(next, "{") {
			pagination = next
		} else {
			pagination = `{"offset":"` + jsonEscape(next) + `"}`
		}
	}
	if int64(len(out)) > count {
		out = out[:count]
	}
	return out, nil
}

// Related fetches related/recommended videos.
func (c *Client) Related(ctx context.Context, bvid string) ([]VideoDetail, error) {
	data, err := c.Get(ctx, "/x/web-interface/archive/related", map[string]string{"bvid": bvid})
	if err != nil {
		return nil, err
	}
	var list []VideoDetail
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, NewError(KindUpstream, "解析相关推荐失败: %v", err).Wrap(err)
	}
	return list, nil
}

// PlayStreams resolves DASH video/audio streams (or a combined durl) for one
// video part. Video prefers AVC for widest player compatibility, then highest
// bandwidth.
func (c *Client) PlayStreams(ctx context.Context, bvid string, cid int64) (*MediaStreams, error) {
	params := map[string]string{
		"bvid":  bvid,
		"cid":   strconv.FormatInt(cid, 10),
		"fnval": "4048",
		"fnver": "0",
		"fourk": "1",
		"qn":    "127",
	}
	data, err := c.GetWBIWith(ctx, "/x/player/wbi/playurl", params, requestMeta{
		Referer: fmt.Sprintf("https://www.bilibili.com/video/%s/", bvid),
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		IsPreview flexBool `json:"is_preview"`
		Dash      *struct {
			Duration  int             `json:"duration"`
			IsPreview flexBool        `json:"is_preview"`
			Video     []rawPlayStream `json:"video"`
			Audio     []rawPlayStream `json:"audio"`
		} `json:"dash"`
		Durl []struct {
			URL       string   `json:"url"`
			BackupURL []string `json:"backup_url"`
		} `json:"durl"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析播放地址失败: %v", err).Wrap(err)
	}
	preview := payload.IsPreview.Bool() || (payload.Dash != nil && payload.Dash.IsPreview.Bool())
	if preview {
		return nil, NewError(KindPermissionDenied, "视频 %s 需要付费/充电解锁，当前仅返回预览片段（购买后可下载完整版）", bvid)
	}
	out := &MediaStreams{}
	if payload.Dash != nil {
		out.Duration = payload.Dash.Duration
		if v := pickMediaStream(payload.Dash.Video, true); v != nil {
			out.Video = v
		}
		if a := pickMediaStream(payload.Dash.Audio, false); a != nil {
			out.Audio = a
		}
	}
	if out.Video == nil && out.Audio == nil {
		for _, d := range payload.Durl {
			u := normalizeURL(d.URL)
			if u == "" {
				continue
			}
			out.CombinedURL = u
			for _, b := range d.BackupURL {
				if b != "" {
					out.CombinedBackup = append(out.CombinedBackup, normalizeURL(b))
				}
			}
			break
		}
	}
	if out.Video == nil && out.CombinedURL == "" {
		if out.Audio != nil {
			return nil, NewError(KindUpstream, "视频 %s 仅能获取音频流，无法下载视频", bvid)
		}
		return nil, NewError(KindPermissionDenied, "无法获取视频流（可能需要付费、充电或大会员解锁，或视频已失效）")
	}
	return out, nil
}

type rawPlayStream struct {
	ID        int      `json:"id"`
	BaseURL   string   `json:"baseUrl"`
	BaseURL2  string   `json:"base_url"`
	BackupURL []string `json:"backupUrl"`
	Bandwidth int64    `json:"bandwidth"`
	Codecs    string   `json:"codecs"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
}

func pickMediaStream(streams []rawPlayStream, preferAVC bool) *MediaStream {
	best := -1
	bestAVC := -1
	for i, st := range streams {
		if firstNonEmpty(st.BaseURL, st.BaseURL2) == "" {
			continue
		}
		if best < 0 || st.Bandwidth > streams[best].Bandwidth {
			best = i
		}
		if strings.Contains(strings.ToLower(st.Codecs), "avc") {
			if bestAVC < 0 || st.Bandwidth > streams[bestAVC].Bandwidth {
				bestAVC = i
			}
		}
	}
	if preferAVC && bestAVC >= 0 {
		best = bestAVC
	}
	if best < 0 {
		return nil
	}
	st := streams[best]
	out := &MediaStream{
		URL:       normalizeURL(firstNonEmpty(st.BaseURL, st.BaseURL2)),
		Bandwidth: st.Bandwidth, Codecs: st.Codecs, Width: st.Width, Height: st.Height,
		QualityID: st.ID,
	}
	for _, b := range st.BackupURL {
		if b != "" {
			out.BackupURLs = append(out.BackupURLs, normalizeURL(b))
		}
	}
	return out
}

// PlayURL resolves the highest-quality audio stream for a video part.
func (c *Client) PlayURL(ctx context.Context, bvid string, cid int64) (*PlayURL, error) {
	streams, err := c.PlayStreams(ctx, bvid, cid)
	if err != nil {
		return nil, err
	}
	if streams.Audio != nil {
		return &PlayURL{
			URL: streams.Audio.URL, BackupURLs: streams.Audio.BackupURLs, Duration: streams.Duration,
		}, nil
	}
	if streams.CombinedURL != "" {
		return &PlayURL{
			URL: streams.CombinedURL, BackupURLs: streams.CombinedBackup, Duration: streams.Duration,
		}, nil
	}
	return nil, NewError(KindNotFound, "无法获取音频流（可能是会员专属或付费视频）")
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	if len(b) >= 2 {
		return string(b[1 : len(b)-1])
	}
	return s
}
