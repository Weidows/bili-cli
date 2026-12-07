package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/auth"
	"github.com/weidows/bili-cli/internal/biliapi"
)

func newAccountCommands(a *App) []*cobra.Command {
	return []*cobra.Command{
		newLoginCommand(a),
		newLogoutCommand(a),
		newStatusCommand(a),
		newWhoamiCommand(a),
		newUnreadCommand(a),
		newMessagesCommand(a),
		newPMCommand(a),
		newSystemCommand(a),
	}
}

func newLoginCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "login",
		Short: "扫码登录 Bilibili",
		Long:  "在终端显示二维码，使用 Bilibili App 扫码登录，成功后保存凭证。",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := auth.QRLogin(cmd.Context(), auth.QRLoginOptions{
				OnQRCode: func(loginURL string) {
					a.printQRCode(loginURL)
				},
				OnScanned: func() {
					fmt.Fprintln(a.Err, "📲 已扫码，请在手机上确认...")
				},
			})
			if err != nil {
				return asBiliError(err)
			}
			if a.Device != nil {
				if cred.Buvid3 == "" {
					cred.Buvid3 = a.Device.Buvid3
				}
				if cred.Buvid4 == "" {
					cred.Buvid4 = a.Device.Buvid4
				}
			}
			if err := a.Store.Save(cred); err != nil {
				return biliapi.NewError(biliapi.KindInternal, "保存凭证失败: %v", err).Wrap(err)
			}
			if a.Format != "" {
				_, err := a.emit(map[string]any{
					"authenticated":   true,
					"saved":           true,
					"credential_path": a.Store.CredentialPath(),
				})
				return err
			}
			fmt.Fprintf(a.Out, "✅ 登录成功，凭证已保存到 %s\n", a.Store.CredentialPath())
			return nil
		},
	}
}

func newLogoutCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "退出登录并删除本地凭证",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.Store.Clear(); err != nil {
				return biliapi.NewError(biliapi.KindInternal, "删除凭证失败: %v", err).Wrap(err)
			}
			if a.Format != "" {
				_, err := a.emit(actionResult("logout", nil))
				return err
			}
			fmt.Fprintln(a.Out, "✅ 已退出登录，本地凭证已删除")
			return nil
		},
	}
}

type statusPayload struct {
	Authenticated bool        `json:"authenticated" yaml:"authenticated"`
	User          userPayload `json:"user" yaml:"user"`
}

func newStatusCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "检查登录状态",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.credential(modeRead)
			if err != nil {
				return err
			}
			nav, err := a.client(cred).Nav(cmd.Context())
			if err != nil {
				return err
			}
			if !nav.IsLogin {
				return biliapi.NewError(biliapi.KindNotAuthenticated, "未登录。使用 bili login 登录。")
			}
			if emitted, err := a.emit(statusPayload{Authenticated: true, User: normalizeNav(nav)}); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "✅ 已登录：%s  (UID: %d)\n", nav.Name, nav.Mid)
			return nil
		},
	}
}

type whoamiPayload struct {
	User     userPayload     `json:"user" yaml:"user"`
	Relation relationPayload `json:"relation" yaml:"relation"`
}

func newWhoamiCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "查看当前登录用户的详细信息",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			nav, err := c.Nav(cmd.Context())
			if err != nil {
				return err
			}
			if !nav.IsLogin {
				return biliapi.NewError(biliapi.KindNotAuthenticated, "登录已过期，请运行 bili login")
			}
			info, ierr := c.MyInfo(cmd.Context())
			if ierr != nil {
				a.logf("获取个人资料失败，改用空间信息: %v", ierr)
				info, ierr = c.UserInfo(cmd.Context(), nav.Mid)
			}
			if ierr != nil {
				a.logf("获取用户资料失败，使用导航栏信息: %v", ierr)
				info = &biliapi.UserInfo{
					Mid:       nav.Mid,
					Name:      nav.Name,
					Level:     nav.Level,
					Coins:     nav.Coins,
					VipType:   nav.VipType,
					VipStatus: nav.VipStatus,
				}
			}
			rel := &biliapi.RelationStat{Following: nav.Following, Follower: nav.Follower}
			if r, rerr := c.RelationStat(cmd.Context(), nav.Mid); rerr == nil {
				rel = r
			} else {
				a.logf("获取关注数据失败: %v", rerr)
			}
			payload := whoamiPayload{
				User:     normalizeUser(info),
				Relation: normalizeRelation(rel),
			}
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			user := payload.User
			fmt.Fprintf(a.Out, "👤 %s  (UID: %s)\n", user.Name, user.ID)
			fmt.Fprintf(a.Out, "⭐ Level %d  |  🪙 硬币 %d", user.Level, user.Coins)
			if user.VIP.Label != "" {
				fmt.Fprintf(a.Out, "  |  🏅 %s", user.VIP.Label)
			}
			fmt.Fprintln(a.Out)
			fmt.Fprintf(a.Out, "👥 粉丝 %s  |  🔔 关注 %s\n",
				formatCount(payload.Relation.Follower), formatCount(payload.Relation.Following))
			if user.Sign != "" {
				fmt.Fprintf(a.Out, "📝 %s\n", user.Sign)
			}
			return nil
		},
	}
}

func asBiliError(err error) error {
	if err == nil {
		return nil
	}
	var be *biliapi.Error
	if errors.As(err, &be) {
		return err
	}
	return &biliapi.Error{Kind: biliapi.KindInternal, Message: err.Error()}
}

func newUnreadCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "unread",
		Short: "查看未读消息数",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			counts, err := a.client(cred).Unread(cmd.Context())
			if err != nil {
				return err
			}
			p := normalizeUnread(counts)
			if emitted, err := a.emit(p); emitted {
				return err
			}
			fmt.Fprintln(a.Out, "📬 未读消息")
			fmt.Fprintf(a.Out, "  回复: %d   @我: %d   点赞: %d\n", p.Reply, p.At, p.Like)
			fmt.Fprintf(a.Out, "  系统通知: %d   UP主助手: %d\n", p.System, p.UP)
			fmt.Fprintf(a.Out, "  投币: %d   弹幕: %d   收藏: %d\n", p.Coin, p.Danmaku, p.Favorite)
			return nil
		},
	}
}

func newMessagesCommand(a *App) *cobra.Command {
	var (
		kind       = "reply"
		cursorID   int64
		cursorTime int64
		max        = 20
	)
	cmd := &cobra.Command{
		Use:   "messages",
		Short: "查看消息通知（回复/@/点赞）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			valid := false
			for _, k := range biliapi.MessageKinds {
				if kind == k {
					valid = true
					break
				}
			}
			if !valid {
				return biliapi.NewError(biliapi.KindInvalidInput, "--type 只能是 reply、at 或 like")
			}
			if max < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 必须大于 0")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			page, err := a.client(cred).Messages(cmd.Context(), kind, cursorID, cursorTime)
			if err != nil {
				return err
			}
			items := make([]messageItemPayload, 0, len(page.Items))
			for i, m := range page.Items {
				if i >= max {
					break
				}
				items = append(items, normalizeMessage(m))
			}
			if emitted, err := a.emit(map[string]any{
				"type":  kind,
				"items": items,
				"next": map[string]any{
					"id": page.NextID, "time": page.NextTime, "is_end": page.IsEnd,
				},
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "暂无消息")
				return nil
			}
			for _, m := range items {
				fmt.Fprintf(a.Out, "  %s  %s\n", m.Author.Name, m.TimeLabel)
				if m.Title != "" {
					fmt.Fprintf(a.Out, "  %s\n", truncate(strings.ReplaceAll(m.Title, "\n", " "), 100))
				}
				if m.Text != "" {
					fmt.Fprintf(a.Out, "  %s\n", truncate(strings.ReplaceAll(m.Text, "\n", " "), 100))
				}
				if m.URI != "" {
					fmt.Fprintf(a.Out, "  🔗 %s\n", m.URI)
				}
				fmt.Fprintln(a.Out)
			}
			if !page.IsEnd && page.NextID != 0 {
				fmt.Fprintf(a.Out, "下一页：bili messages --type %s --id %d --time %d\n", kind, page.NextID, page.NextTime)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&kind, "type", "reply", "消息类型：reply、at、like")
	cmd.Flags().Int64Var(&cursorID, "id", 0, "分页游标 id（上一页返回的 next.id）")
	cmd.Flags().Int64Var(&cursorTime, "time", 0, "分页游标时间（上一页返回的 next.time）")
	cmd.Flags().IntVarP(&max, "max", "n", 20, "显示条数")
	return cmd
}
