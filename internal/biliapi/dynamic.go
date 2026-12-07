package biliapi

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

const dynamicFeatures = "itemOpusStyle,listOnlyfans,opusBigCover,onlyfansVote,decorationCard,onlyfansAssetsV2,forwardListHidden,ugcDelete"

// DynamicFeed fetches the "following" dynamic timeline.
func (c *Client) DynamicFeed(ctx context.Context, offset string) (*DynamicFeed, error) {
	params := map[string]string{
		"type":     "all",
		"offset":   offset,
		"features": dynamicFeatures,
	}
	data, err := c.Get(ctx, "/x/polymer/web-dynamic/v1/feed/all", params)
	if err != nil {
		return nil, err
	}
	return parseDynamicFeed(data)
}

// SpaceDynamics fetches a user's posted dynamics.
func (c *Client) SpaceDynamics(ctx context.Context, mid int64, offset string) (*DynamicFeed, error) {
	params := withFingerprint(map[string]string{
		"host_mid":        strconv.FormatInt(mid, 10),
		"offset":          offset,
		"features":        dynamicFeatures,
		"timezone_offset": "-480",
	})
	data, err := c.GetWBIWith(ctx, "/x/polymer/web-dynamic/v1/feed/space", params, requestMeta{
		Referer: dynamicReferer,
	})
	if err != nil {
		return nil, err
	}
	return parseDynamicFeed(data)
}

func parseDynamicFeed(data json.RawMessage) (*DynamicFeed, error) {
	var payload struct {
		Items   []rawDynamic `json:"items"`
		Offset  flexString   `json:"offset"`
		NextOff flexString   `json:"next_offset"`
		HasMore bool         `json:"has_more"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析动态失败: %v", err).Wrap(err)
	}
	out := &DynamicFeed{Offset: string(payload.Offset)}
	if out.Offset == "" {
		out.Offset = string(payload.NextOff)
	}
	out.Items = make([]DynamicItem, 0, len(payload.Items))
	for _, item := range payload.Items {
		out.Items = append(out.Items, item.normalize())
	}
	return out, nil
}

type rawDynamic struct {
	IDStr   string `json:"id_str"`
	Type    string `json:"type"`
	Modules struct {
		ModuleAuthor struct {
			Mid     flexInt64 `json:"mid"`
			Name    string    `json:"name"`
			PubTS   flexInt64 `json:"pub_ts"`
			PubTime string    `json:"pub_time"`
		} `json:"module_author"`
		ModuleDynamic struct {
			Desc *struct {
				Text string `json:"text"`
			} `json:"desc"`
			Major *struct {
				Archive *struct {
					BVID  string `json:"bvid"`
					Desc  string `json:"desc"`
					Title string `json:"title"`
				} `json:"archive"`
				Article *struct {
					Title string `json:"title"`
					Desc  string `json:"desc"`
				} `json:"article"`
				Opus *struct {
					Title   string `json:"title"`
					Summary struct {
						Text string `json:"text"`
					} `json:"summary"`
				} `json:"opus"`
				Draw *struct {
					Items []struct {
						Description string `json:"description"`
					} `json:"items"`
				} `json:"draw"`
			} `json:"major"`
		} `json:"module_dynamic"`
		ModuleStat struct {
			Comment *struct {
				Count flexInt64 `json:"count"`
			} `json:"comment"`
			Like *struct {
				Count flexInt64 `json:"count"`
			} `json:"like"`
		} `json:"module_stat"`
	} `json:"modules"`
}

func (r rawDynamic) normalize() DynamicItem {
	item := DynamicItem{
		ID:             r.IDStr,
		AuthorName:     r.Modules.ModuleAuthor.Name,
		PublishedAt:    r.Modules.ModuleAuthor.PubTS.Int64(),
		PublishedLabel: r.Modules.ModuleAuthor.PubTime,
		Type:           r.Type,
	}
	md := r.Modules.ModuleDynamic
	if md.Desc != nil {
		item.Text = strings.TrimSpace(md.Desc.Text)
	}
	if md.Major != nil {
		switch {
		case md.Major.Archive != nil:
			item.Title = md.Major.Archive.Title
			if item.Text == "" {
				item.Text = strings.TrimSpace(md.Major.Archive.Desc)
			}
		case md.Major.Article != nil:
			item.Title = md.Major.Article.Title
			if item.Text == "" {
				item.Text = strings.TrimSpace(md.Major.Article.Desc)
			}
		case md.Major.Opus != nil:
			item.Title = md.Major.Opus.Title
			if item.Text == "" {
				item.Text = strings.TrimSpace(md.Major.Opus.Summary.Text)
			}
		case md.Major.Draw != nil:
			parts := make([]string, 0, len(md.Major.Draw.Items))
			for _, d := range md.Major.Draw.Items {
				if s := strings.TrimSpace(d.Description); s != "" {
					parts = append(parts, s)
				}
			}
			if item.Text == "" {
				item.Text = strings.Join(parts, " ")
			}
		}
	}
	if st := r.Modules.ModuleStat; st.Like != nil || st.Comment != nil {
		if st.Like != nil {
			item.Like = st.Like.Count.Int64()
		}
		if st.Comment != nil {
			item.Comment = st.Comment.Count.Int64()
		}
	}
	return item
}

// PostTextDynamic publishes a plain-text dynamic and returns its id.
func (c *Client) PostTextDynamic(ctx context.Context, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", NewError(KindInvalidInput, "动态内容不能为空")
	}
	csrf, err := c.csrf()
	if err != nil {
		return "", err
	}
	var body struct {
		DynReq struct {
			Content struct {
				Contents []struct {
					RawText string `json:"raw_text"`
					Type    int    `json:"type"`
					BizID   string `json:"biz_id"`
				} `json:"contents"`
			} `json:"content"`
			Scene int `json:"scene"`
			Meta  struct {
				AppMeta struct {
					From    string `json:"from"`
					MobiApp string `json:"mobi_app"`
				} `json:"app_meta"`
			} `json:"meta"`
		} `json:"dyn_req"`
	}
	body.DynReq.Content.Contents = append(body.DynReq.Content.Contents, struct {
		RawText string `json:"raw_text"`
		Type    int    `json:"type"`
		BizID   string `json:"biz_id"`
	}{RawText: text, Type: 1})
	body.DynReq.Scene = 1
	body.DynReq.Meta.AppMeta.From = "create.dynamic.web"
	body.DynReq.Meta.AppMeta.MobiApp = "web"

	data, err := c.PostJSON(ctx, "/x/dynamic/feed/create/dyn?csrf="+EncodeURIComponent(csrf), body, requestMeta{
		Referer: dynamicReferer,
		Origin:  "https://t.bilibili.com",
	})
	if err != nil {
		return "", err
	}
	var payload struct {
		DynIDStr flexString `json:"dyn_id_str"`
		DynID    flexInt64  `json:"dyn_id"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", NewError(KindUpstream, "解析发布结果失败: %v", err).Wrap(err)
	}
	id := string(payload.DynIDStr)
	if id == "" {
		id = strconv.FormatInt(payload.DynID.Int64(), 10)
	}
	return id, nil
}

// DeleteDynamic removes a dynamic by id (legacy VC endpoint, still used by web).
func (c *Client) DeleteDynamic(ctx context.Context, dynamicID int64) error {
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostFormURL(ctx, c.vcURL+"/dynamic_svr/v1/dynamic_svr/rm_dynamic", map[string]string{
		"dynamic_id": strconv.FormatInt(dynamicID, 10),
		"csrf_token": csrf,
		"csrf":       csrf,
	}, requestMeta{Referer: dynamicReferer, Origin: "https://t.bilibili.com"})
	return err
}

// DynamicDetail fetches a single dynamic using the current polymer endpoint.
func (c *Client) DynamicDetail(ctx context.Context, id string) (*DynamicItem, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, NewError(KindInvalidInput, "动态 ID 不能为空")
	}
	data, err := c.Get(ctx, "/x/polymer/web-dynamic/v1/detail", map[string]string{"id": id})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Item *rawDynamic `json:"item"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析动态详情失败: %v", err).Wrap(err)
	}
	if payload.Item == nil {
		return nil, NewError(KindNotFound, "未找到动态: %s", id)
	}
	item := payload.Item.normalize()
	if item.ID == "" {
		item.ID = id
	}
	return &item, nil
}

// LikeDynamic likes or unlikes a dynamic.
func (c *Client) LikeDynamic(ctx context.Context, id string, undo bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return NewError(KindInvalidInput, "动态 ID 不能为空")
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	up := "1"
	if undo {
		up = "2"
	}
	_, err = c.PostForm(ctx, "/x/dynamic/feed/dyn/thumb", map[string]string{
		"dynamic_id": id,
		"up":         up,
		"csrf":       csrf,
	}, requestMeta{Referer: dynamicReferer, Origin: "https://t.bilibili.com"})
	return err
}
