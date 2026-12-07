package biliapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// LikeComment likes (or unlikes) a comment on a video.
func (c *Client) LikeComment(ctx context.Context, aid, rpid int64, undo bool) error {
	csrf, err := c.csrf()
	if err != nil {
		return err
	}
	action := "1"
	if undo {
		action = "0"
	}
	_, err = c.PostForm(ctx, "/x/v2/reply/action", map[string]string{
		"oid":    strconv.FormatInt(aid, 10),
		"type":   "1",
		"rpid":   strconv.FormatInt(rpid, 10),
		"action": action,
		"csrf":   csrf,
	}, requestMeta{Referer: videoRefererByAID(aid), Origin: "https://www.bilibili.com"})
	return err
}

// ReplyComment posts a reply to a video comment and returns the new comment id.
// root is the top-level comment id for deep replies and may be 0.
func (c *Client) ReplyComment(ctx context.Context, aid, root, parent int64, message string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", NewError(KindInvalidInput, "评论内容不能为空")
	}
	if utf8.RuneCountInString(message) > 1000 {
		return "", NewError(KindInvalidInput, "评论内容不能超过 1000 字符")
	}
	csrf, err := c.csrf()
	if err != nil {
		return "", err
	}
	data, err := c.PostForm(ctx, "/x/v2/reply/add", map[string]string{
		"oid":     strconv.FormatInt(aid, 10),
		"type":    "1",
		"root":    strconv.FormatInt(root, 10),
		"parent":  strconv.FormatInt(parent, 10),
		"message": message,
		"plat":    "1",
		"csrf":    csrf,
	}, requestMeta{Referer: videoRefererByAID(aid), Origin: "https://www.bilibili.com"})
	if err != nil {
		return "", err
	}
	var payload struct {
		Rpid    flexInt64 `json:"rpid"`
		RpidStr string    `json:"rpid_str"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", NewError(KindUpstream, "解析评论结果失败: %v", err).Wrap(err)
	}
	id := payload.RpidStr
	if id == "" {
		id = strconv.FormatInt(payload.Rpid.Int64(), 10)
	}
	return id, nil
}

func videoRefererByAID(aid int64) string {
	if aid > 0 {
		return fmt.Sprintf("https://www.bilibili.com/video/av%d/", aid)
	}
	return webReferer
}
