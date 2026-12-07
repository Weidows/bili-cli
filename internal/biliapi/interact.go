package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
)

// Like likes (or unlikes) a video.
func (c *Client) Like(ctx context.Context, bvid string, undo bool) error {
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	like := "1"
	if undo {
		like = "0"
	}
	_, err = c.PostForm(ctx, "/x/web-interface/archive/like", map[string]string{
		"bvid": bvid,
		"like": like,
		"csrf": csrf,
	}, requestMeta{Referer: videoReferer(bvid), Origin: "https://www.bilibili.com"})
	return err
}

// Coin adds 1 or 2 coins to a video.
func (c *Client) Coin(ctx context.Context, bvid string, num int) error {
	if num < 1 || num > 2 {
		return NewError(KindInvalidInput, "投币数量只能是 1 或 2")
	}
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	_, err = c.PostForm(ctx, "/x/web-interface/coin/add", map[string]string{
		"bvid":     bvid,
		"multiply": fmt.Sprintf("%d", num),
		"csrf":     csrf,
	}, requestMeta{Referer: videoReferer(bvid), Origin: "https://www.bilibili.com"})
	return err
}

// Triple performs like + coin + favorite in one call.
func (c *Client) Triple(ctx context.Context, bvid string) (*TripleResult, error) {
	csrf, err := c.csrf()
	if err != nil {
		return nil, err
	}
	data, err := c.PostForm(ctx, "/x/web-interface/archive/like/triple", map[string]string{
		"bvid": bvid,
		"csrf": csrf,
	}, requestMeta{Referer: videoReferer(bvid), Origin: "https://www.bilibili.com"})
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析三连结果失败: %v", err).Wrap(err)
	}
	return &TripleResult{
		Like:     truthy(payload["like"]),
		Coin:     truthy(payload["coin"]),
		Favorite: truthy(payload["multiply"]) || truthy(payload["fav"]),
	}, nil
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x == "1" || x == "true"
	}
	return false
}

func videoReferer(bvid string) string {
	return "https://www.bilibili.com/video/" + bvid + "/"
}
