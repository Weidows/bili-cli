package biliapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// IMMessage is one private message.
type IMMessage struct {
	Seqno        int64
	SenderUID    int64
	ReceiverID   int64
	ReceiverType int
	MsgType      int
	Text         string
	RawContent   string
	Timestamp    int64
	Status       int
	FromMe       bool
}

// IMPage is one page of private message history.
type IMPage struct {
	Messages []IMMessage
	HasMore  bool
	MinSeqno int64
	MaxSeqno int64
}

// IMSession is one conversation in the private message session list.
type IMSession struct {
	TalkerID      int64
	SessionType   int
	SystemMsgType int
	GroupName     string
	UnreadCount   int64
	SessionTS     int64
	LastSender    int64
	LastTimestamp int64
	LastType      int
	LastText      string
	Name          string
}

// IMSessionPage is one page of conversations.
type IMSessionPage struct {
	Sessions []IMSession
	HasMore  bool
}

// SessionTypeByName maps CLI-friendly names to Bilibili session types.
func SessionTypeByName(name string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "all":
		return 4, true
	case "users", "user":
		return 1, true
	case "unfollowed":
		return 2, true
	case "fans", "fansgroup":
		return 3, true
	case "system":
		return 7, true
	case "blocked":
		return 5, true
	default:
		return 0, false
	}
}

// Sessions fetches a page of private-message conversations.
func (c *Client) Sessions(ctx context.Context, sessionType, size int) (*IMSessionPage, error) {
	if sessionType < 1 || sessionType > 9 {
		return nil, NewError(KindInvalidInput, "无效的会话类型: %d", sessionType)
	}
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	data, err := c.GetURL(ctx, c.vcURL+"/session_svr/v1/session_svr/get_sessions", map[string]string{
		"session_type":  strconv.Itoa(sessionType),
		"group_fold":    "0",
		"unfollow_fold": "0",
		"sort_rule":     "2",
		"size":          strconv.Itoa(size),
		"build":         "0",
		"mobi_app":      "web",
	}, requestMeta{Referer: "https://message.bilibili.com/"})
	if err != nil {
		return nil, err
	}
	var payload struct {
		SessionList []struct {
			TalkerID      flexInt64 `json:"talker_id"`
			SessionType   flexInt64 `json:"session_type"`
			SystemMsgType flexInt64 `json:"system_msg_type"`
			GroupName     string    `json:"group_name"`
			UnreadCount   flexInt64 `json:"unread_count"`
			SessionTS     flexInt64 `json:"session_ts"`
			LastMsg       *struct {
				SenderUID  flexInt64 `json:"sender_uid"`
				ReceiverID flexInt64 `json:"receiver_id"`
				MsgType    flexInt64 `json:"msg_type"`
				Content    string    `json:"content"`
				Timestamp  flexInt64 `json:"timestamp"`
			} `json:"last_msg"`
		} `json:"session_list"`
		HasMore flexInt64 `json:"has_more"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析私信会话失败: %v", err).Wrap(err)
	}
	page := &IMSessionPage{HasMore: payload.HasMore.Int64() != 0, Sessions: make([]IMSession, 0, len(payload.SessionList))}
	for _, s := range payload.SessionList {
		item := IMSession{
			TalkerID:      s.TalkerID.Int64(),
			SessionType:   int(s.SessionType),
			SystemMsgType: int(s.SystemMsgType),
			GroupName:     s.GroupName,
			UnreadCount:   s.UnreadCount.Int64(),
			SessionTS:     s.SessionTS.Int64() / 1_000_000,
		}
		if s.LastMsg != nil {
			item.LastSender = s.LastMsg.SenderUID.Int64()
			item.LastTimestamp = s.LastMsg.Timestamp.Int64()
			item.LastType = int(s.LastMsg.MsgType)
			item.LastText = parseIMMessageContent(item.LastType, s.LastMsg.Content)
		}
		page.Sessions = append(page.Sessions, item)
	}
	return page, nil
}

// UserCards fetches display names for a list of user ids, best effort.
func (c *Client) UserCards(ctx context.Context, uids []int64) map[int64]string {
	out := map[int64]string{}
	if len(uids) == 0 {
		return out
	}
	for start := 0; start < len(uids); start += 50 {
		end := start + 50
		if end > len(uids) {
			end = len(uids)
		}
		parts := make([]string, 0, end-start)
		for _, id := range uids[start:end] {
			if id > 0 {
				parts = append(parts, strconv.FormatInt(id, 10))
			}
		}
		if len(parts) == 0 {
			continue
		}
		data, err := c.GetURL(ctx, c.vcURL+"/account/v1/user/cards", map[string]string{
			"uids": strings.Join(parts, ","),
		}, requestMeta{Referer: "https://message.bilibili.com/"})
		if err != nil {
			c.logf("获取会话用户名片失败: %v", err)
			continue
		}
		var arr []struct {
			Mid  flexInt64 `json:"mid"`
			Name string    `json:"name"`
		}
		if json.Unmarshal(data, &arr) == nil {
			for _, u := range arr {
				if u.Mid.Int64() > 0 && u.Name != "" {
					out[u.Mid.Int64()] = u.Name
				}
			}
			continue
		}
		var obj map[string]struct {
			Mid  flexInt64 `json:"mid"`
			Name string    `json:"name"`
		}
		if json.Unmarshal(data, &obj) == nil {
			for _, u := range obj {
				if u.Mid.Int64() > 0 && u.Name != "" {
					out[u.Mid.Int64()] = u.Name
				}
			}
		}
	}
	return out
}

// PrivateMessages fetches private message history with one talker.
func (c *Client) PrivateMessages(ctx context.Context, talkerID int64, sessionType, size int) (*IMPage, error) {
	if talkerID <= 0 {
		return nil, NewError(KindInvalidInput, "无效的会话 ID: %d", talkerID)
	}
	if sessionType < 1 || sessionType > 2 {
		sessionType = 1
	}
	if size <= 0 {
		size = 50
	}
	if size > 2000 {
		size = 2000
	}
	data, err := c.GetURL(ctx, c.vcURL+"/svr_sync/v1/svr_sync/fetch_session_msgs", map[string]string{
		"talker_id":        strconv.FormatInt(talkerID, 10),
		"session_type":     strconv.Itoa(sessionType),
		"size":             strconv.Itoa(size),
		"sender_device_id": "1",
		"build":            "0",
		"mobi_app":         "web",
	}, requestMeta{Referer: "https://message.bilibili.com/"})
	if err != nil {
		return nil, err
	}
	var payload struct {
		Messages []struct {
			SenderUID    flexInt64 `json:"sender_uid"`
			ReceiverID   flexInt64 `json:"receiver_id"`
			ReceiverType flexInt64 `json:"receiver_type"`
			MsgType      flexInt64 `json:"msg_type"`
			Content      string    `json:"content"`
			Seqno        flexInt64 `json:"msg_seqno"`
			Timestamp    flexInt64 `json:"timestamp"`
			Status       flexInt64 `json:"msg_status"`
		} `json:"messages"`
		HasMore  flexInt64 `json:"has_more"`
		MinSeqno flexInt64 `json:"min_seqno"`
		MaxSeqno flexInt64 `json:"max_seqno"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, NewError(KindUpstream, "解析私信记录失败: %v", err).Wrap(err)
	}
	selfUID := int64(0)
	if c.cred != nil {
		selfUID = c.cred.UserID()
	}
	if selfUID == 0 {
		selfUID, _ = c.SelfUID(ctx)
	}
	page := &IMPage{
		HasMore:  payload.HasMore.Int64() != 0,
		MinSeqno: payload.MinSeqno.Int64(),
		MaxSeqno: payload.MaxSeqno.Int64(),
		Messages: make([]IMMessage, 0, len(payload.Messages)),
	}
	for _, m := range payload.Messages {
		page.Messages = append(page.Messages, IMMessage{
			Seqno:        m.Seqno.Int64(),
			SenderUID:    m.SenderUID.Int64(),
			ReceiverID:   m.ReceiverID.Int64(),
			ReceiverType: int(m.ReceiverType),
			MsgType:      int(m.MsgType),
			Text:         parseIMMessageContent(int(m.MsgType), m.Content),
			RawContent:   m.Content,
			Timestamp:    m.Timestamp.Int64(),
			Status:       int(m.Status),
			FromMe:       selfUID != 0 && m.SenderUID.Int64() == selfUID,
		})
	}
	// The API returns newest first; callers usually want chronological order.
	for i, j := 0, len(page.Messages)-1; i < j; i, j = i+1, j-1 {
		page.Messages[i], page.Messages[j] = page.Messages[j], page.Messages[i]
	}
	return page, nil
}

// SendPrivateMessage sends a plain-text private message and returns msg_key.
func (c *Client) SendPrivateMessage(ctx context.Context, receiverID int64, text string) (int64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, NewError(KindInvalidInput, "私信内容不能为空")
	}
	if len([]byte(text)) > 2000 {
		return 0, NewError(KindInvalidInput, "私信内容不能超过 2000 字节")
	}
	if receiverID <= 0 {
		return 0, NewError(KindInvalidInput, "无效的接收者 UID: %d", receiverID)
	}
	csrf, err := c.csrf()
	if err != nil {
		return 0, err
	}
	selfUID := int64(0)
	if c.cred != nil {
		selfUID = c.cred.UserID()
	}
	if selfUID == 0 {
		selfUID, err = c.SelfUID(ctx)
		if err != nil {
			return 0, err
		}
	}
	devID, err := newUUID()
	if err != nil {
		return 0, NewError(KindInternal, "生成设备 ID 失败: %v", err)
	}
	content, err := json.Marshal(map[string]string{"content": text})
	if err != nil {
		return 0, NewError(KindInternal, "序列化私信失败: %v", err)
	}
	now := time.Now().Unix()
	data, err := c.PostFormURLWBI(ctx, c.vcURL+"/web_im/v1/web_im/send_msg", map[string]string{
		"w_sender_uid":  strconv.FormatInt(selfUID, 10),
		"w_receiver_id": strconv.FormatInt(receiverID, 10),
		"w_dev_id":      devID,
	}, map[string]string{
		"msg[sender_uid]":       strconv.FormatInt(selfUID, 10),
		"msg[receiver_id]":      strconv.FormatInt(receiverID, 10),
		"msg[receiver_type]":    "1",
		"msg[msg_type]":         "1",
		"msg[msg_status]":       "0",
		"msg[dev_id]":           devID,
		"msg[timestamp]":        strconv.FormatInt(now, 10),
		"msg[new_face_version]": "1",
		"msg[content]":          string(content),
		"csrf":                  csrf,
		"csrf_token":            csrf,
		"build":                 "0",
		"mobi_app":              "web",
	}, requestMeta{Referer: "https://message.bilibili.com/", Origin: "https://message.bilibili.com"})
	if err != nil {
		return 0, err
	}
	var payload struct {
		MsgKey flexInt64 `json:"msg_key"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return 0, NewError(KindUpstream, "解析私信发送结果失败: %v", err).Wrap(err)
	}
	return payload.MsgKey.Int64(), nil
}

func parseIMMessageContent(msgType int, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) == nil {
		if s, ok := m["content"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
		title, _ := m["title"].(string)
		text, _ := m["text"].(string)
		if title != "" || text != "" {
			return strings.TrimSpace(title + " " + text)
		}
		if _, ok := m["url"]; ok {
			return "[图片]"
		}
		if _, ok := m["face"]; ok {
			return "[表情]"
		}
		if s, ok := m["desc"].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	if msgType == 2 {
		return "[图片]"
	}
	if strings.HasPrefix(raw, "{") {
		return fmt.Sprintf("[消息类型 %d]", msgType)
	}
	return raw
}

func newUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
