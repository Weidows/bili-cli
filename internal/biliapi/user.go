package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Nav calls /x/web-interface/nav. A logged-out session returns IsLogin=false
// without an error, which is what `bili status` needs.
func (c *Client) Nav(ctx context.Context) (*NavData, error) {
	c.ensureDevice(ctx)
	env, err := c.fetch(ctx, "GET", c.baseURL+"/x/web-interface/nav", nil, "", requestMeta{Referer: webReferer})
	if err != nil {
		return nil, err
	}
	if env.Code != 0 && env.Code != -101 {
		return nil, mapUpstreamCode(env.Code, firstNonEmpty(env.Message, env.Msg))
	}
	var raw struct {
		IsLogin   bool      `json:"isLogin"`
		Mid       flexInt64 `json:"mid"`
		Uname     string    `json:"uname"`
		Face      string    `json:"face"`
		Coins     float64   `json:"coins"`
		Money     flexInt64 `json:"money"`
		VipStatus flexInt64 `json:"vipStatus"`
		VipType   flexInt64 `json:"vipType"`
		Following flexInt64 `json:"following"`
		Fans      flexInt64 `json:"fans"`
		LevelInfo struct {
			CurrentLevel flexInt64 `json:"current_level"`
		} `json:"level_info"`
	}
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, &raw); err != nil {
			return nil, NewError(KindUpstream, "解析登录状态失败: %v", err).Wrap(err)
		}
	}
	nav := &NavData{
		IsLogin:   raw.IsLogin,
		Mid:       raw.Mid.Int64(),
		Name:      raw.Uname,
		Face:      raw.Face,
		Level:     int(raw.LevelInfo.CurrentLevel),
		Coins:     int(raw.Coins),
		Money:     raw.Money.Int64(),
		VipType:   int(raw.VipType),
		VipStatus: int(raw.VipStatus),
		Following: raw.Following.Int64(),
		Follower:  raw.Fans.Int64(),
	}
	if nav.IsLogin && nav.Mid == 0 && c.cred != nil {
		nav.Mid = c.cred.UserID()
	}
	return nav, nil
}

// SelfUID returns the logged-in user id without an extra API call when the
// credential contains DedeUserID.
func (c *Client) SelfUID(ctx context.Context) (int64, error) {
	if c.cred != nil {
		if id := c.cred.UserID(); id > 0 {
			return id, nil
		}
	}
	nav, err := c.Nav(ctx)
	if err != nil {
		return 0, err
	}
	if !nav.IsLogin {
		return 0, NewError(KindNotAuthenticated, "未登录，请运行 bili login")
	}
	return nav.Mid, nil
}

// MyInfo fetches the logged-in user's own profile, including sign and coins.
func (c *Client) MyInfo(ctx context.Context) (*UserInfo, error) {
	data, err := c.Get(ctx, "/x/space/myinfo", nil)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Mid   flexInt64 `json:"mid"`
		Name  string    `json:"name"`
		Sex   string    `json:"sex"`
		Face  string    `json:"face"`
		Sign  string    `json:"sign"`
		Level flexInt64 `json:"level"`
		Coins flexInt64 `json:"coins"`
		Vip   struct {
			Type   flexInt64 `json:"type"`
			Status flexInt64 `json:"status"`
		} `json:"vip"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析个人资料失败: %v", err).Wrap(err)
	}
	if raw.Mid.Int64() == 0 {
		return nil, NewError(KindUpstream, "个人资料缺少 mid")
	}
	return &UserInfo{
		Mid:       raw.Mid.Int64(),
		Name:      raw.Name,
		Sex:       raw.Sex,
		Face:      raw.Face,
		Sign:      raw.Sign,
		Level:     int(raw.Level),
		Coins:     int(raw.Coins),
		VipType:   int(raw.Vip.Type),
		VipStatus: int(raw.Vip.Status),
	}, nil
}

// UserInfo fetches a user-space profile. It falls back to the card endpoint
// when the space endpoint is blocked by risk control.
func (c *Client) UserInfo(ctx context.Context, mid int64) (*UserInfo, error) {
	if mid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的 UID: %d", mid)
	}
	params := withFingerprint(map[string]string{"mid": strconv.FormatInt(mid, 10)})
	data, err := c.GetWBIWith(ctx, "/x/space/wbi/acc/info", params, requestMeta{
		Referer: fmt.Sprintf("https://space.bilibili.com/%d", mid),
	})
	if err == nil {
		var raw struct {
			Mid       int64  `json:"mid"`
			Name      string `json:"name"`
			Sex       string `json:"sex"`
			Face      string `json:"face"`
			Sign      string `json:"sign"`
			Level     int    `json:"level"`
			Coins     int    `json:"coins"`
			IsFollow  bool   `json:"is_followed"`
			VipStatus int    `json:"vipStatus"`
			Vip       struct {
				Type   int `json:"type"`
				Status int `json:"status"`
			} `json:"vip"`
		}
		if jerr := json.Unmarshal(data, &raw); jerr == nil && raw.Mid > 0 {
			return &UserInfo{
				Mid:        raw.Mid,
				Name:       raw.Name,
				Sex:        raw.Sex,
				Face:       raw.Face,
				Sign:       raw.Sign,
				Level:      raw.Level,
				Coins:      raw.Coins,
				VipStatus:  raw.Vip.Status,
				VipType:    raw.Vip.Type,
				IsFollowed: raw.IsFollow,
			}, nil
		}
	}
	// Fallback: the card endpoint is lightweight and usually not risk-gated.
	if card, cardErr := c.userCard(ctx, mid); cardErr == nil {
		if card.Name != "" {
			c.logf("空间信息接口受限，已回退到 card 接口")
			return card, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return nil, NewError(KindNotFound, "未找到用户: %d", mid)
}

func (c *Client) userCard(ctx context.Context, mid int64) (*UserInfo, error) {
	data, err := c.Get(ctx, "/x/web-interface/card", map[string]string{"mid": strconv.FormatInt(mid, 10)})
	if err != nil {
		return nil, err
	}
	var raw struct {
		Card struct {
			Mid       int64  `json:"mid"`
			Name      string `json:"name"`
			Face      string `json:"face"`
			Sign      string `json:"sign"`
			LevelInfo struct {
				CurrentLevel int `json:"current_level"`
			} `json:"level_info"`
			Vip struct {
				Type   int `json:"type"`
				Status int `json:"status"`
			} `json:"vip"`
		} `json:"card"`
		Follower     int64 `json:"follower"`
		ArchiveCount int64 `json:"archive_count"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析用户名片失败: %v", err).Wrap(err)
	}
	return &UserInfo{
		Mid:          raw.Card.Mid,
		Name:         raw.Card.Name,
		Face:         raw.Card.Face,
		Sign:         raw.Card.Sign,
		Level:        raw.Card.LevelInfo.CurrentLevel,
		VipType:      raw.Card.Vip.Type,
		VipStatus:    raw.Card.Vip.Status,
		Follower:     raw.Follower,
		ArchiveCount: raw.ArchiveCount,
	}, nil
}

// RelationStat fetches following/follower counters.
func (c *Client) RelationStat(ctx context.Context, mid int64) (*RelationStat, error) {
	data, err := c.Get(ctx, "/x/relation/stat", map[string]string{"vmid": strconv.FormatInt(mid, 10)})
	if err != nil {
		return nil, err
	}
	var raw struct {
		Following flexInt64 `json:"following"`
		Follower  flexInt64 `json:"follower"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析关注数据失败: %v", err).Wrap(err)
	}
	return &RelationStat{Following: raw.Following.Int64(), Follower: raw.Follower.Int64()}, nil
}

// UserVideos fetches an uploader's latest videos. It uses the WBI space
// endpoint with the required fingerprint parameters, and falls back to the
// lighter recommendation endpoint when space risk control rejects the call.
func (c *Client) UserVideos(ctx context.Context, mid int64, count int) ([]UserVideo, error) {
	if mid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的 UID: %d", mid)
	}
	unlimited := count <= 0
	if unlimited {
		count = 1_000_000
	}
	ps := 50
	if !unlimited && count < ps {
		ps = count
	}
	referer := fmt.Sprintf("https://space.bilibili.com/%d/video", mid)
	var out []UserVideo
	var firstErr error
	for pn := 1; len(out) < count && pn <= 200; pn++ {
		params := withFingerprint(map[string]string{
			"mid":           strconv.FormatInt(mid, 10),
			"pn":            strconv.Itoa(pn),
			"ps":            strconv.Itoa(ps),
			"order":         "pubdate",
			"index":         "1",
			"order_avoided": "true",
			"platform":      "web",
			"web_location":  "333.1387",
		})
		data, err := c.GetWBIWith(ctx, "/x/space/wbi/arc/search", params, requestMeta{Referer: referer})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			break
		}
		var payload struct {
			List struct {
				Vlist []struct {
					AID         flexInt64  `json:"aid"`
					BVID        string     `json:"bvid"`
					Title       string     `json:"title"`
					Author      string     `json:"author"`
					Mid         flexInt64  `json:"mid"`
					Description string     `json:"description"`
					Pic         string     `json:"pic"`
					Length      flexString `json:"length"`
					Play        flexInt64  `json:"play"`
					Created     flexInt64  `json:"created"`
				} `json:"vlist"`
			} `json:"list"`
			Page struct {
				Count flexInt64 `json:"count"`
			} `json:"page"`
		}
		if err := json.Unmarshal(data, &payload); err != nil {
			firstErr = NewError(KindUpstream, "解析用户视频列表失败: %v", err).Wrap(err)
			break
		}
		if len(payload.List.Vlist) == 0 {
			break
		}
		for _, v := range payload.List.Vlist {
			out = append(out, UserVideo{
				BVID:     v.BVID,
				AID:      v.AID.Int64(),
				Title:    v.Title,
				Author:   v.Author,
				AuthorID: v.Mid.Int64(),
				Duration: parseClockDuration(string(v.Length)),
				Play:     v.Play.Int64(),
				Created:  v.Created.Int64(),
				Pic:      v.Pic,
				Desc:     v.Description,
			})
			if len(out) >= count {
				break
			}
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	if firstErr != nil {
		c.logf("arc/search 失败，尝试 recArchivesByKeywords: %v", firstErr)
		fallbackCount := count
		if fallbackCount > 50 {
			fallbackCount = 50
		}
		fallback, ferr := c.userVideosFallback(ctx, mid, fallbackCount)
		if ferr == nil {
			return fallback, nil
		}
		return nil, firstErr
	}
	return nil, nil
}

func (c *Client) userVideosFallback(ctx context.Context, mid int64, count int) ([]UserVideo, error) {
	data, err := c.Get(ctx, "/x/series/recArchivesByKeywords", map[string]string{
		"mid":      strconv.FormatInt(mid, 10),
		"keywords": "",
		"ps":       strconv.Itoa(count),
		"pn":       "1",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Archives []struct {
			AID      flexInt64 `json:"aid"`
			BVID     string    `json:"bvid"`
			Title    string    `json:"title"`
			Desc     string    `json:"desc"`
			Pic      string    `json:"pic"`
			Duration flexInt64
			Stat     struct {
				View flexInt64 `json:"view"`
			} `json:"stat"`
			Pubdate flexInt64 `json:"pubdate"`
			UpMid   flexInt64 `json:"upMid"`
		} `json:"archives"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析用户视频列表失败: %v", err).Wrap(err)
	}
	out := make([]UserVideo, 0, len(payload.Archives))
	for _, a := range payload.Archives {
		out = append(out, UserVideo{
			BVID:     a.BVID,
			AID:      a.AID.Int64(),
			Title:    a.Title,
			AuthorID: a.UpMid.Int64(),
			Duration: int(a.Duration),
			Play:     a.Stat.View.Int64(),
			Created:  a.Pubdate.Int64(),
			Pic:      a.Pic,
			Desc:     a.Desc,
		})
		if len(out) >= count {
			break
		}
	}
	return out, nil
}

// Followings fetches one page of the logged-in user's following list.
func (c *Client) Followings(ctx context.Context, mid int64, page int) (*FollowingPage, error) {
	if page <= 0 {
		page = 1
	}
	data, err := c.Get(ctx, "/x/relation/followings", map[string]string{
		"vmid":  strconv.FormatInt(mid, 10),
		"pn":    strconv.Itoa(page),
		"ps":    "20",
		"order": "desc",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		List []struct {
			Mid   int64  `json:"mid"`
			Uname string `json:"uname"`
			Sign  string `json:"sign"`
		} `json:"list"`
		Total flexInt64 `json:"total"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析关注列表失败: %v", err).Wrap(err)
	}
	out := &FollowingPage{Total: payload.Total.Int64(), Items: make([]FollowingUser, 0, len(payload.List))}
	for _, u := range payload.List {
		out.Items = append(out.Items, FollowingUser{Mid: u.Mid, Name: u.Uname, Sign: u.Sign})
	}
	return out, nil
}

// Follow adds a user to the following list.
func (c *Client) Follow(ctx context.Context, uid int64) error {
	return c.modifyRelation(ctx, uid, 1)
}

// Unfollow removes a user from the following list.
func (c *Client) Unfollow(ctx context.Context, uid int64) error {
	return c.modifyRelation(ctx, uid, 2)
}

func (c *Client) modifyRelation(ctx context.Context, uid int64, act int) error {
	if uid <= 0 {
		return NewError(KindInvalidInput, "无效的 UID: %d", uid)
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/relation/modify", map[string]string{
		"fid":    strconv.FormatInt(uid, 10),
		"act":    strconv.Itoa(act),
		"re_src": "11",
		"csrf":   csrf,
	}, requestMeta{Referer: spaceReferer, Origin: "https://space.bilibili.com"})
	return err
}

// Fans fetches one page of a user's follower list.
func (c *Client) Fans(ctx context.Context, mid int64, page int) (*FollowingPage, error) {
	if mid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的 UID: %d", mid)
	}
	if page <= 0 {
		page = 1
	}
	data, err := c.Get(ctx, "/x/relation/fans", map[string]string{
		"vmid": strconv.FormatInt(mid, 10),
		"pn":   strconv.Itoa(page),
		"ps":   "20",
	})
	if err != nil {
		return nil, err
	}
	var payload struct {
		List []struct {
			Mid   flexInt64 `json:"mid"`
			Uname string    `json:"uname"`
			Sign  string    `json:"sign"`
		} `json:"list"`
		Total flexInt64 `json:"total"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析粉丝列表失败: %v", err).Wrap(err)
	}
	out := &FollowingPage{Total: payload.Total.Int64(), Items: make([]FollowingUser, 0, len(payload.List))}
	for _, u := range payload.List {
		out.Items = append(out.Items, FollowingUser{Mid: u.Mid.Int64(), Name: u.Uname, Sign: u.Sign})
	}
	return out, nil
}

func (c *Client) csrf() (string, error) {
	if c.cred == nil || !c.cred.HasSession() {
		return "", NewError(KindNotAuthenticated, "此操作需要登录，请运行 bili login")
	}
	if strings.TrimSpace(c.cred.BiliJCT) == "" {
		return "", NewError(KindPermissionDenied, "当前凭证缺少 bili_jct，无法执行写操作；请运行 bili login 重新登录")
	}
	return c.cred.BiliJCT, nil
}
