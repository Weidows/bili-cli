package biliapi

import (
	"context"
	"encoding/json"
)

// VideoTags fetches a video's tags from the public tag endpoint.
func (c *Client) VideoTags(ctx context.Context, bvid string) ([]VideoTag, error) {
	if bvid == "" {
		return nil, NewError(KindInvalidInput, "BV 号不能为空")
	}
	data, err := c.Get(ctx, "/x/tag/archive/tags", map[string]string{"bvid": bvid})
	if err != nil {
		return nil, err
	}
	var raw []struct {
		TagID   flexInt64 `json:"tag_id"`
		TagName string    `json:"tag_name"`
		TagType string    `json:"tag_type"`
		JumpURL string    `json:"jump_url"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, NewError(KindUpstream, "解析视频标签失败: %v", err).Wrap(err)
	}
	out := make([]VideoTag, 0, len(raw))
	for _, t := range raw {
		out = append(out, VideoTag{
			ID:   t.TagID.Int64(),
			Name: t.TagName,
			Type: t.TagType,
			URL:  t.JumpURL,
		})
	}
	return out, nil
}
