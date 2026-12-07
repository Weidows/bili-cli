package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

type imSessionPayload struct {
	ID            int64  `json:"id" yaml:"id"`
	Name          string `json:"name" yaml:"name"`
	Type          int    `json:"type" yaml:"type"`
	TypeName      string `json:"type_name" yaml:"type_name"`
	SystemMsgType int    `json:"system_msg_type" yaml:"system_msg_type"`
	Unread        int64  `json:"unread" yaml:"unread"`
	LastMessage   string `json:"last_message" yaml:"last_message"`
	LastTime      string `json:"last_time" yaml:"last_time"`
	LastTimestamp int64  `json:"last_timestamp" yaml:"last_timestamp"`
}

type imMessagePayload struct {
	Seqno     int64  `json:"seqno" yaml:"seqno"`
	SenderID  int64  `json:"sender_id" yaml:"sender_id"`
	FromMe    bool   `json:"from_me" yaml:"from_me"`
	Type      int    `json:"type" yaml:"type"`
	TypeName  string `json:"type_name" yaml:"type_name"`
	Text      string `json:"text" yaml:"text"`
	Time      string `json:"time" yaml:"time"`
	TimeLabel string `json:"time_label" yaml:"time_label"`
	Timestamp int64  `json:"timestamp" yaml:"timestamp"`
}

func newPMCommand(a *App) *cobra.Command {
	var (
		pmType      = "all"
		sessionType = 1
		max         = 20
	)
	cmd := &cobra.Command{
		Use:   "pm [UID]",
		Short: "私信：会话列表或聊天记录",
		Long: `不带参数时列出私信会话；带 UID 时查看与对方的聊天记录。
使用 --type 过滤会话（all/users/system/unfollowed/fans/blocked）。`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return runPMHistory(a, cmd, args[0], sessionType, max)
			}
			return runPMSessions(a, cmd, pmType, max, "pm")
		},
	}
	cmd.Flags().StringVar(&pmType, "type", "all", "会话类型：all/users/system/unfollowed/fans/blocked")
	cmd.Flags().IntVar(&sessionType, "session-type", 1, "聊天对象类型：1 用户，2 粉丝团")
	cmd.Flags().IntVarP(&max, "max", "n", 20, "显示数量（列表 1-100，记录 1-2000）")
	cmd.AddCommand(newPMSendCommand(a))
	return cmd
}

func newPMSendCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "send <UID> <内容>",
		Short: "发送私信",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, ok := parseUID(args[0])
			if !ok {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的 UID: %s", args[0])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			msgKey, err := a.client(cred).SendPrivateMessage(cmd.Context(), uid, args[1])
			if err != nil {
				return err
			}
			payload := actionResult("pm_send", map[string]any{
				"receiver_id": uid, "msg_key": msgKey, "text": args[1],
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "💬 已发送私信给 UID=%d\n", uid)
			return nil
		},
	}
}

func newSystemCommand(a *App) *cobra.Command {
	var max = 20
	cmd := &cobra.Command{
		Use:   "system",
		Short: "查看系统通知会话列表",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runIMSessions(a, cmd, 7, max, "system")
		},
	}
	cmd.Flags().IntVarP(&max, "max", "n", 20, "显示数量（1-100）")
	return cmd
}

func runPMSessions(a *App, cmd *cobra.Command, typeName string, max int, command string) error {
	sessionType, ok := biliapi.SessionTypeByName(typeName)
	if !ok {
		return biliapi.NewError(biliapi.KindInvalidInput, "未知会话类型: %s", typeName)
	}
	return runIMSessions(a, cmd, sessionType, max, command)
}

func runIMSessions(a *App, cmd *cobra.Command, sessionType, max int, command string) error {
	if max < 1 || max > 100 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-100")
	}
	cred, err := a.requireLogin(false)
	if err != nil {
		return err
	}
	c := a.client(cred)
	ctx := cmd.Context()
	page, err := c.Sessions(ctx, sessionType, max)
	if err != nil {
		return err
	}
	names := sessionUserNames(ctx, c, page.Sessions)
	items := make([]imSessionPayload, 0, len(page.Sessions))
	for _, s := range page.Sessions {
		name := sessionDisplayName(s, names)
		items = append(items, imSessionPayload{
			ID:            s.TalkerID,
			Name:          name,
			Type:          s.SessionType,
			TypeName:      sessionTypeName(s),
			SystemMsgType: s.SystemMsgType,
			Unread:        s.UnreadCount,
			LastMessage:   s.LastText,
			LastTime:      formatISOTimestamp(s.LastTimestamp),
			LastTimestamp: s.LastTimestamp,
		})
	}
	if emitted, err := a.emit(map[string]any{
		"type": sessionType, "sessions": items, "has_more": page.HasMore,
	}); emitted {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(a.Out, "暂无会话")
		return nil
	}
	rows := make([][]string, 0, len(items))
	for _, s := range items {
		unread := ""
		if s.Unread > 0 {
			unread = strconv.FormatInt(s.Unread, 10)
		}
		rows = append(rows, []string{
			s.TypeName,
			strconv.FormatInt(s.ID, 10),
			truncate(s.Name, 16),
			unread,
			truncate(strings.ReplaceAll(s.LastMessage, "\n", " "), 36),
			formatTimestamp(s.LastTimestamp),
		})
	}
	title := "💬 私信会话"
	if sessionType == 7 {
		title = "🔔 系统通知会话"
	}
	a.printTable(tableOptions{
		Title:      title,
		Headers:    []string{"类型", "ID", "名称", "未读", "最后消息", "时间"},
		Rows:       rows,
		RightAlign: []int{4},
	})
	if command == "system" || sessionType == 7 {
		fmt.Fprintln(a.Out, "\n使用 bili pm <ID> 查看具体通知内容。")
	}
	return nil
}

func runPMHistory(a *App, cmd *cobra.Command, rawUID string, sessionType, max int) error {
	if max < 1 || max > 2000 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-2000")
	}
	ctx := cmd.Context()
	cred, err := a.requireLogin(false)
	if err != nil {
		return err
	}
	c := a.client(cred)
	uid, err := a.resolveUID(ctx, rawUID)
	if err != nil {
		return err
	}
	page, err := c.PrivateMessages(ctx, uid, sessionType, max)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("UID %d", uid)
	if names := c.UserCards(ctx, []int64{uid}); names[uid] != "" {
		name = names[uid]
	}
	items := make([]imMessagePayload, 0, len(page.Messages))
	for _, m := range page.Messages {
		items = append(items, imMessagePayload{
			Seqno:     m.Seqno,
			SenderID:  m.SenderUID,
			FromMe:    m.FromMe,
			Type:      m.MsgType,
			TypeName:  imMessageTypeName(m.MsgType),
			Text:      m.Text,
			Time:      formatISOTimestamp(m.Timestamp),
			TimeLabel: formatTimestamp(m.Timestamp),
			Timestamp: m.Timestamp,
		})
	}
	if emitted, err := a.emit(map[string]any{
		"talker_id": uid, "name": name, "session_type": sessionType,
		"has_more": page.HasMore, "messages": items,
	}); emitted {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintln(a.Out, "暂无聊天记录")
		return nil
	}
	fmt.Fprintf(a.Out, "💬 与 %s (UID: %d) 的聊天记录\n\n", name, uid)
	for _, m := range items {
		who := name
		if m.FromMe {
			who = "我"
		}
		text := m.Text
		if text == "" {
			text = m.TypeName
		}
		fmt.Fprintf(a.Out, "[%s] %s: %s\n", m.TimeLabel, who, text)
	}
	return nil
}

func sessionUserNames(ctx context.Context, c *biliapi.Client, sessions []biliapi.IMSession) map[int64]string {
	ids := make([]int64, 0, len(sessions))
	for _, s := range sessions {
		if s.TalkerID > 0 {
			ids = append(ids, s.TalkerID)
		}
	}
	return c.UserCards(ctx, ids)
}

func sessionDisplayName(s biliapi.IMSession, names map[int64]string) string {
	if s.GroupName != "" {
		return s.GroupName
	}
	if names[s.TalkerID] != "" {
		return names[s.TalkerID]
	}
	if s.SystemMsgType != 0 || s.SessionType == 7 {
		return "系统通知"
	}
	return "UID " + strconv.FormatInt(s.TalkerID, 10)
}

func sessionTypeName(s biliapi.IMSession) string {
	if s.SystemMsgType != 0 || s.SessionType == 7 {
		return "系统"
	}
	switch s.SessionType {
	case 1:
		return "用户"
	case 2:
		return "粉丝团"
	default:
		return fmt.Sprintf("类型 %d", s.SessionType)
	}
}

func imMessageTypeName(t int) string {
	switch t {
	case 1:
		return "文本"
	case 2:
		return "图片"
	case 10:
		return "系统卡片"
	case 6:
		return "分享"
	case 7:
		return "语音"
	case 11:
		return "撤回"
	default:
		return fmt.Sprintf("类型 %d", t)
	}
}
