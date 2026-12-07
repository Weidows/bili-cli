package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func newWriteCommands(a *App) []*cobra.Command {
	return []*cobra.Command{
		newLikeCommand(a),
		newCoinCommand(a),
		newTripleCommand(a),
		newFollowCommand(a),
		newUnfollowCommand(a),
		newFavoriteCommand(a),
		newCommentLikeCommand(a),
		newCommentReplyCommand(a),
		newDynamicLikeCommand(a),
		newDynamicPostCommand(a),
		newDynamicDeleteCommand(a),
	}
}

func newLikeCommand(a *App) *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "like <BV号或URL>",
		Short: "点赞视频（--undo 取消点赞）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			bvid, err := c.ResolveVideo(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if err := c.Like(cmd.Context(), bvid, undo); err != nil {
				return err
			}
			action := "like"
			if undo {
				action = "unlike"
			}
			payload := actionResult(action, map[string]any{"bvid": bvid, "undo": undo})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if undo {
				fmt.Fprintf(a.Out, "👎 已取消点赞: %s\n", bvid)
			} else {
				fmt.Fprintf(a.Out, "👍 已点赞: %s\n", bvid)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&undo, "undo", false, "取消点赞")
	return cmd
}

func newCoinCommand(a *App) *cobra.Command {
	num := 1
	cmd := &cobra.Command{
		Use:   "coin <BV号或URL>",
		Short: "给视频投币（1 或 2 枚）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if num != 1 && num != 2 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--num 只能是 1 或 2")
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			bvid, err := c.ResolveVideo(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if err := c.Coin(cmd.Context(), bvid, num); err != nil {
				return err
			}
			payload := actionResult("coin", map[string]any{"bvid": bvid, "coins": num})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🪙 已投 %d 枚硬币: %s\n", num, bvid)
			return nil
		},
	}
	cmd.Flags().IntVarP(&num, "num", "n", 1, "投币数量（1 或 2）")
	return cmd
}

func newTripleCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "triple <BV号或URL>",
		Short: "一键三连（点赞 + 投币 + 收藏）",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			bvid, err := c.ResolveVideo(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			result, err := c.Triple(cmd.Context(), bvid)
			if err != nil {
				return err
			}
			payload := actionResult("triple", map[string]any{
				"bvid": bvid,
				"result": map[string]any{
					"like":     result.Like,
					"coin":     result.Coin,
					"favorite": result.Favorite,
				},
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🎉 一键三连成功: %s\n", bvid)
			parts := make([]string, 0, 3)
			if result.Like {
				parts = append(parts, "👍 点赞")
			}
			if result.Coin {
				parts = append(parts, "🪙 投币")
			}
			if result.Favorite {
				parts = append(parts, "⭐ 收藏")
			}
			if len(parts) > 0 {
				fmt.Fprintf(a.Out, "  %s\n", strings.Join(parts, " + "))
			}
			return nil
		},
	}
}

func newUnfollowCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "unfollow <UID>",
		Short: "取消关注某个 UP 主",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, ok := parseUID(args[0])
			if !ok {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的 UID: %s", args[0])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				confirmed, err := a.confirm(fmt.Sprintf("确认取消关注 UID=%d 吗？", uid))
				if err != nil {
					return err
				}
				if !confirmed {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := a.client(cred).Unfollow(cmd.Context(), uid); err != nil {
				return err
			}
			payload := actionResult("unfollow", map[string]any{"uid": uid})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "✅ 已取消关注 UID=%d\n", uid)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newDynamicPostCommand(a *App) *cobra.Command {
	var fromFile string
	cmd := &cobra.Command{
		Use:   "dynamic-post [文本]",
		Short: "发布一条纯文本动态",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			text := ""
			if len(args) > 0 {
				text = args[0]
			}
			if fromFile != "" {
				b, err := os.ReadFile(fromFile)
				if err != nil {
					return biliapi.NewError(biliapi.KindInvalidInput, "读取动态文件失败: %v", err).Wrap(err)
				}
				text = string(b)
			}
			text = strings.TrimSpace(text)
			if text == "" {
				return biliapi.NewError(biliapi.KindInvalidInput, "请提供动态文本：位置参数或 --from-file")
			}
			dynamicID, err := a.client(cred).PostTextDynamic(cmd.Context(), text)
			if err != nil {
				return err
			}
			payload := actionResult("dynamic_post", map[string]any{"dynamic_id": dynamicID, "text": text})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if dynamicID != "" {
				fmt.Fprintf(a.Out, "✅ 已发布动态: %s\n", dynamicID)
			} else {
				fmt.Fprintln(a.Out, "✅ 已发布动态")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&fromFile, "from-file", "", "从文件读取动态文本")
	return cmd
}

func newDynamicDeleteCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "dynamic-delete <动态ID>",
		Short: "删除一条动态",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || id <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的动态 ID: %s", args[0])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				confirmed, err := a.confirm(fmt.Sprintf("确认删除动态 %d 吗？", id))
				if err != nil {
					return err
				}
				if !confirmed {
					fmt.Fprintln(a.Out, "已取消删除")
					return nil
				}
			}
			if err := a.client(cred).DeleteDynamic(cmd.Context(), id); err != nil {
				return err
			}
			payload := actionResult("dynamic_delete", map[string]any{"dynamic_id": strconv.FormatInt(id, 10)})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🗑️ 已删除动态: %d\n", id)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newFavoriteCommand(a *App) *cobra.Command {
	var (
		folder int64
		undo   bool
	)
	cmd := &cobra.Command{
		Use:   "favorite <BV号或URL>",
		Short: "收藏或取消收藏视频",
		Long:  "使用 --folder 指定收藏夹 ID（可用 bili favorites 查看），--undo 取消收藏。",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if folder <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "请使用 --folder 指定收藏夹 ID")
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, bvid, err := a.resolveVideoInfo(ctx, c, args[0])
			if err != nil {
				return err
			}
			if err := c.FavoriteVideo(ctx, info.AID, folder, undo); err != nil {
				return err
			}
			action := "favorite"
			if undo {
				action = "unfavorite"
			}
			payload := actionResult(action, map[string]any{
				"bvid": bvid, "aid": info.AID, "folder_id": folder,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if undo {
				fmt.Fprintf(a.Out, "⭐ 已从收藏夹 %d 取消收藏: %s\n", folder, bvid)
			} else {
				fmt.Fprintf(a.Out, "⭐ 已收藏到收藏夹 %d: %s\n", folder, bvid)
			}
			return nil
		},
	}
	cmd.Flags().Int64Var(&folder, "folder", 0, "收藏夹 ID")
	cmd.Flags().BoolVar(&undo, "undo", false, "取消收藏")
	return cmd
}

func newCommentLikeCommand(a *App) *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "comment-like <BV号或URL> <评论ID>",
		Short: "点赞或取消点赞评论",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			rpid, err := strconv.ParseInt(strings.TrimSpace(args[1]), 10, 64)
			if err != nil || rpid <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的评论 ID: %s", args[1])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, bvid, err := a.resolveVideoInfo(ctx, c, args[0])
			if err != nil {
				return err
			}
			if err := c.LikeComment(ctx, info.AID, rpid, undo); err != nil {
				return err
			}
			action := "comment_like"
			if undo {
				action = "comment_unlike"
			}
			payload := actionResult(action, map[string]any{
				"bvid": bvid, "aid": info.AID, "rpid": rpid,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if undo {
				fmt.Fprintf(a.Out, "👎 已取消点赞评论 %d\n", rpid)
			} else {
				fmt.Fprintf(a.Out, "👍 已点赞评论 %d\n", rpid)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&undo, "undo", false, "取消点赞")
	return cmd
}

func newCommentReplyCommand(a *App) *cobra.Command {
	var root int64
	cmd := &cobra.Command{
		Use:   "comment-reply <BV号或URL> <评论ID> <内容>",
		Short: "回复视频评论",
		Long:  "默认回复到目标评论下；回复二级评论时可用 --root 指定根评论 ID。",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			rpid, err := strconv.ParseInt(strings.TrimSpace(args[1]), 10, 64)
			if err != nil || rpid <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的评论 ID: %s", args[1])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, bvid, err := a.resolveVideoInfo(ctx, c, args[0])
			if err != nil {
				return err
			}
			newID, err := c.ReplyComment(ctx, info.AID, root, rpid, args[2])
			if err != nil {
				return err
			}
			payload := actionResult("comment_reply", map[string]any{
				"bvid": bvid, "aid": info.AID, "rpid": rpid,
				"new_rpid": newID, "message": args[2],
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if newID != "" {
				fmt.Fprintf(a.Out, "💬 已回复评论 %d，新评论 ID: %s\n", rpid, newID)
			} else {
				fmt.Fprintf(a.Out, "💬 已回复评论 %d\n", rpid)
			}
			return nil
		},
	}
	cmd.Flags().Int64Var(&root, "root", 0, "根评论 ID（回复二级及更深评论时使用）")
	return cmd
}

func newFollowCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "follow <UID>",
		Short: "关注某个 UP 主",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, ok := parseUID(args[0])
			if !ok {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的 UID: %s", args[0])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if err := a.client(cred).Follow(cmd.Context(), uid); err != nil {
				return err
			}
			payload := actionResult("follow", map[string]any{"uid": uid})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "✅ 已关注 UID=%d\n", uid)
			return nil
		},
	}
}

func newDynamicLikeCommand(a *App) *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "dynamic-like <动态ID>",
		Short: "点赞或取消点赞动态",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if id == "" {
				return biliapi.NewError(biliapi.KindInvalidInput, "动态 ID 不能为空")
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if err := a.client(cred).LikeDynamic(cmd.Context(), id, undo); err != nil {
				return err
			}
			action := "dynamic_like"
			if undo {
				action = "dynamic_unlike"
			}
			payload := actionResult(action, map[string]any{"dynamic_id": id})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			if undo {
				fmt.Fprintf(a.Out, "👎 已取消点赞动态 %s\n", id)
			} else {
				fmt.Fprintf(a.Out, "👍 已点赞动态 %s\n", id)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&undo, "undo", false, "取消点赞")
	return cmd
}
