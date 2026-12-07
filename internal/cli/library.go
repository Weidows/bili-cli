package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func newLibraryCommands(a *App) []*cobra.Command {
	return []*cobra.Command{
		newFavoritesCommand(a),
		newFollowingCommand(a),
		newHistoryCommand(a),
		newWatchLaterCommand(a),
		newFansCommand(a),
		newFeedCommand(a),
		newMyDynamicsCommand(a),
	}
}

func newFavoritesCommand(a *App) *cobra.Command {
	var (
		page    = 1
		keyword string
		order   string
		tid     int64
	)
	cmd := &cobra.Command{
		Use:   "favorites [收藏夹ID]",
		Short: "浏览与管理收藏夹",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			if order != "" && order != "mtime" && order != "view" && order != "pubtime" {
				return biliapi.NewError(biliapi.KindInvalidInput, "--order 只能是 mtime、view 或 pubtime")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			uid, err := c.SelfUID(ctx)
			if err != nil {
				return err
			}
			if len(args) == 0 {
				folders, err := c.FavoriteFolders(ctx, uid)
				if err != nil {
					return err
				}
				items := make([]favoriteFolderPayload, 0, len(folders))
				for _, f := range folders {
					items = append(items, normalizeFavoriteFolder(f))
				}
				if emitted, err := a.emit(items); emitted {
					return err
				}
				if len(items) == 0 {
					fmt.Fprintln(a.Out, "未找到收藏夹")
					return nil
				}
				rows := make([][]string, 0, len(items))
				for _, f := range items {
					attrs := []string{"公开"}
					if f.Privacy == 1 {
						attrs[0] = "私密"
					}
					if f.Default {
						attrs = append(attrs, "默认")
					}
					rows = append(rows, []string{
						strconv.FormatInt(f.ID, 10), f.Title, strconv.Itoa(f.MediaCount), strings.Join(attrs, " / "),
					})
				}
				a.printTable(tableOptions{
					Title:      "📂 收藏夹列表",
					Headers:    []string{"ID", "名称", "视频数", "属性"},
					Rows:       rows,
					RightAlign: []int{3},
				})
				fmt.Fprintln(a.Out, "\n使用 bili favorites <ID> 查看收藏夹内容")
				return nil
			}
			favID, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || favID <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的收藏夹 ID: %s", args[0])
			}
			result, err := c.FavoriteContentFiltered(ctx, favID, biliapi.FavoriteContentOptions{
				Page: page, PageSize: 20, Keyword: keyword, Order: order, TID: tid,
			})
			if err != nil {
				return err
			}
			items := make([]favoriteMediaPayload, 0, len(result.Media))
			for _, m := range result.Media {
				items = append(items, normalizeFavoriteMedia(m))
			}
			if emitted, err := a.emit(map[string]any{
				"folder_id": favID,
				"page":      page,
				"page_size": 20,
				"keyword":   keyword,
				"order":     order,
				"tid":       tid,
				"has_more":  result.HasMore,
				"items":     items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "收藏夹为空或没有匹配内容")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, m := range items {
				id := m.BVID
				if id == "" {
					id = strconv.FormatInt(m.AID, 10)
				}
				title := m.Title
				if m.Invalid {
					title = "[失效] " + title
				}
				rows = append(rows, []string{
					strconv.Itoa(1 + (page-1)*20 + i),
					id,
					truncate(title, 40),
					truncate(m.Upper.Name, 12),
					m.Duration,
					formatCount(m.Play),
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("📂 收藏夹 #%d  (第 %d 页)", favID, page),
				Headers:    []string{"#", "BV号", "标题", "UP主", "时长", "播放"},
				Rows:       rows,
				RightAlign: []int{6},
			})
			if result.HasMore {
				fmt.Fprintf(a.Out, "\n还有更多内容，使用 bili favorites %d --page %d 查看下一页\n", favID, page+1)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().StringVarP(&keyword, "keyword", "k", "", "在收藏夹内搜索关键字")
	cmd.Flags().StringVar(&order, "order", "", "排序：mtime、view、pubtime")
	cmd.Flags().Int64Var(&tid, "tid", 0, "按分区 tid 过滤")
	cmd.AddCommand(
		newFavoritesCreateCommand(a),
		newFavoritesEditCommand(a),
		newFavoritesDeleteCommand(a),
		newFavoritesInfoCommand(a),
		newFavoritesAddCommand(a),
		newFavoritesRemoveCommand(a),
		newFavoritesCleanCommand(a),
		newFavoritesMoveCommand(a),
		newFavoritesCopyCommand(a),
		newFavoritesIDsCommand(a),
		newFavoritesCollectedCommand(a),
	)
	return cmd
}

func newFollowingCommand(a *App) *cobra.Command {
	page := 1
	cmd := &cobra.Command{
		Use:   "following",
		Short: "查看关注列表",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			uid, err := c.SelfUID(ctx)
			if err != nil {
				return err
			}
			result, err := c.Followings(ctx, uid, page)
			if err != nil {
				return err
			}
			items := make([]followingUserPayload, 0, len(result.Items))
			for _, u := range result.Items {
				items = append(items, normalizeFollowingUser(u))
			}
			if emitted, err := a.emit(map[string]any{
				"page":  page,
				"total": result.Total,
				"items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "关注列表为空")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, u := range items {
				rows = append(rows, []string{
					strconv.Itoa(1 + (page-1)*20 + i),
					u.ID,
					truncate(u.Name, 16),
					truncate(u.Sign, 40),
				})
			}
			a.printTable(tableOptions{
				Title:   fmt.Sprintf("🔔 关注列表  (共 %d, 第 %d 页)", result.Total, page),
				Headers: []string{"#", "UID", "用户名", "签名"},
				Rows:    rows,
			})
			if result.Total > int64(page*20) {
				fmt.Fprintf(a.Out, "\n使用 bili following --page %d 查看下一页\n", page+1)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	return cmd
}

func newHistoryCommand(a *App) *cobra.Command {
	var (
		page  = 1
		count = 30
	)
	cmd := &cobra.Command{
		Use:   "history",
		Short: "查看观看历史",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			if count < 1 || count > 30 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-30（B 站接口单页上限）")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			result, err := a.client(cred).History(cmd.Context(), page, count)
			if err != nil {
				return err
			}
			items := make([]historyItemPayload, 0, len(result.Items))
			for _, h := range result.Items {
				items = append(items, normalizeHistoryItem(h))
			}
			shown := len(items)
			if shown > count {
				shown = count
			}
			if emitted, err := a.emit(map[string]any{
				"page":  page,
				"count": shown,
				"items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "观看历史为空")
				return nil
			}
			rows := make([][]string, 0, len(result.Items))
			for i, h := range result.Items {
				id := h.BVID
				if id == "" && h.OID != 0 {
					id = strconv.FormatInt(h.OID, 10)
				}
				rows = append(rows, []string{
					strconv.Itoa(i + 1),
					id,
					truncate(h.Title, 36),
					truncate(h.Author, 12),
					formatTimestamp(h.ViewAt),
				})
			}
			a.printTable(tableOptions{
				Title:   fmt.Sprintf("🕘 观看历史  (第 %d 页)", page),
				Headers: []string{"#", "标识", "标题", "UP主", "观看时间"},
				Rows:    rows,
			})
			if result.HasMore {
				fmt.Fprintf(a.Out, "\n使用 bili history --page %d 查看下一页\n", page+1)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&count, "max", "n", 30, "显示数量（1-30）")
	cmd.AddCommand(newHistoryDeleteCommand(a), newHistoryClearCommand(a))
	return cmd
}

func newWatchLaterCommand(a *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "watch-later",
		Short: "查看稍后再看列表",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			result, err := a.client(cred).WatchLater(cmd.Context())
			if err != nil {
				return err
			}
			items := make([]watchLaterItemPayload, 0, len(result.Items))
			for _, w := range result.Items {
				items = append(items, normalizeWatchLater(w))
			}
			if emitted, err := a.emit(map[string]any{"count": result.Count, "items": items}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "稍后再看列表为空")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, w := range items {
				if i >= 30 {
					break
				}
				rows = append(rows, []string{
					strconv.Itoa(i + 1), w.BVID, truncate(w.Title, 36),
					truncate(w.Author, 12), w.Duration,
				})
			}
			a.printTable(tableOptions{
				Title:   fmt.Sprintf("⏰ 稍后再看  (共 %d 个)", result.Count),
				Headers: []string{"#", "BV号", "标题", "UP主", "时长"},
				Rows:    rows,
			})
			return nil
		},
	}
	cmd.AddCommand(
		newWatchLaterAddCommand(a),
		newWatchLaterRemoveCommand(a),
		newWatchLaterClearCommand(a),
	)
	return cmd
}

func newFeedCommand(a *App) *cobra.Command {
	offset := ""
	cmd := &cobra.Command{
		Use:   "feed",
		Short: "查看关注动态时间线",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			result, err := a.client(cred).DynamicFeed(cmd.Context(), offset)
			if err != nil {
				return err
			}
			items := make([]dynamicPayload, 0, len(result.Items))
			for _, d := range result.Items {
				items = append(items, normalizeDynamic(d))
			}
			if emitted, err := a.emit(map[string]any{"items": items, "next_offset": result.Offset}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "暂无动态")
				return nil
			}
			printDynamics(a, items, 15)
			if result.Offset != "" {
				fmt.Fprintf(a.Out, "\n下一页：bili feed --offset %s\n", result.Offset)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&offset, "offset", "", "分页游标；留空为最新")
	return cmd
}

func newMyDynamicsCommand(a *App) *cobra.Command {
	var (
		offset = ""
		count  = 20
	)
	cmd := &cobra.Command{
		Use:   "my-dynamics",
		Short: "查看我发布的动态",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if count < 1 || count > 50 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-50")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			uid, err := c.SelfUID(ctx)
			if err != nil {
				return err
			}
			result, err := c.SpaceDynamics(ctx, uid, offset)
			if err != nil {
				return err
			}
			items := make([]dynamicPayload, 0, count)
			for i, d := range result.Items {
				if i >= count {
					break
				}
				items = append(items, normalizeDynamic(d))
			}
			if emitted, err := a.emit(map[string]any{
				"offset":      offset,
				"next_offset": result.Offset,
				"items":       items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "暂无我发布的动态")
				return nil
			}
			printDynamics(a, items, count)
			if result.Offset != "" && result.Offset != offset {
				fmt.Fprintf(a.Out, "\n下一页：bili my-dynamics --offset %s\n", result.Offset)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&offset, "offset", "", "分页游标；留空为最新")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示条数（1-50）")
	return cmd
}

func printDynamics(a *App, items []dynamicPayload, limit int) {
	for i, d := range items {
		if i >= limit {
			break
		}
		when := d.PublishedLabel
		if when == "" {
			when = d.PublishedAt
			if len(when) >= 16 {
				when = strings.Replace(when[:16], "T", " ", 1)
			}
		}
		fmt.Fprintf(a.Out, "  %s  %s\n", d.Author.Name, when)
		if d.Title != "" {
			fmt.Fprintf(a.Out, "  📺 %s\n", truncate(d.Title, 60))
		}
		if d.Text != "" {
			fmt.Fprintf(a.Out, "  %s\n", truncate(strings.ReplaceAll(d.Text, "\n", " "), 100))
		}
		if d.Stats.Like != 0 || d.Stats.Comment != 0 {
			fmt.Fprintf(a.Out, "  👍 %s  💬 %s\n", formatCount(d.Stats.Like), formatCount(d.Stats.Comment))
		}
		fmt.Fprintln(a.Out)
	}
}

func newHistoryDeleteCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <BV号或URL>",
		Short: "删除单条观看历史",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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
			if !yes {
				ok, cerr := a.confirm(fmt.Sprintf("确认删除 %s 的观看历史？", bvid))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := c.DeleteHistory(ctx, info.AID); err != nil {
				return err
			}
			payload := actionResult("history_delete", map[string]any{"bvid": bvid, "aid": info.AID})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🗑️ 已删除 %s 的观看历史\n", bvid)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newHistoryClearCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "clear",
		Short: "清空全部观看历史",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm("确认清空全部观看历史？")
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := a.client(cred).ClearHistory(cmd.Context()); err != nil {
				return err
			}
			payload := actionResult("history_clear", nil)
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintln(a.Out, "✅ 已清空观看历史")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newWatchLaterAddCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "add <BV号或URL>",
		Short: "添加到稍后再看",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatchLaterMutation(a, cmd, args[0], true)
		},
	}
}

func newWatchLaterRemoveCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <BV号或URL>",
		Short: "从稍后再看移除",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatchLaterMutation(a, cmd, args[0], false)
		},
	}
}

func runWatchLaterMutation(a *App, cmd *cobra.Command, input string, add bool) error {
	cred, err := a.requireLogin(true)
	if err != nil {
		return err
	}
	c := a.client(cred)
	ctx := cmd.Context()
	info, bvid, err := a.resolveVideoInfo(ctx, c, input)
	if err != nil {
		return err
	}
	action := "watch_later_remove"
	if add {
		action = "watch_later_add"
		err = c.AddWatchLater(ctx, info.AID)
	} else {
		err = c.RemoveWatchLater(ctx, info.AID)
	}
	if err != nil {
		return err
	}
	payload := actionResult(action, map[string]any{"bvid": bvid, "aid": info.AID})
	if emitted, err := a.emit(payload); emitted {
		return err
	}
	if add {
		fmt.Fprintf(a.Out, "⏰ 已添加到稍后再看: %s\n", bvid)
	} else {
		fmt.Fprintf(a.Out, "🗑️ 已从稍后再看移除: %s\n", bvid)
	}
	return nil
}

func newWatchLaterClearCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "clear",
		Short: "清空稍后再看列表",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm("确认清空稍后再看列表？")
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := a.client(cred).ClearWatchLater(cmd.Context()); err != nil {
				return err
			}
			payload := actionResult("watch_later_clear", nil)
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintln(a.Out, "✅ 已清空稍后再看列表")
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newFansCommand(a *App) *cobra.Command {
	page := 1
	cmd := &cobra.Command{
		Use:   "fans [UID或用户名]",
		Short: "查看粉丝列表",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			var uid int64
			if len(args) > 0 {
				uid, err = a.resolveUID(ctx, args[0])
			} else {
				uid, err = c.SelfUID(ctx)
			}
			if err != nil {
				return err
			}
			result, err := c.Fans(ctx, uid, page)
			if err != nil {
				return err
			}
			items := make([]followingUserPayload, 0, len(result.Items))
			for _, u := range result.Items {
				items = append(items, normalizeFollowingUser(u))
			}
			if emitted, err := a.emit(map[string]any{
				"page": page, "total": result.Total, "items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "粉丝列表为空或不可见")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, u := range items {
				rows = append(rows, []string{
					strconv.Itoa(1 + (page-1)*20 + i),
					u.ID,
					truncate(u.Name, 16),
					truncate(u.Sign, 40),
				})
			}
			a.printTable(tableOptions{
				Title:   fmt.Sprintf("👥 粉丝列表  (共 %d, 第 %d 页)", result.Total, page),
				Headers: []string{"#", "UID", "用户名", "签名"},
				Rows:    rows,
			})
			if result.Total > int64(page*20) {
				fmt.Fprintf(a.Out, "\n使用 bili fans --page %d 查看下一页\n", page+1)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	return cmd
}

func newFavoritesCreateCommand(a *App) *cobra.Command {
	var (
		private bool
		intro   string
		cover   string
	)
	cmd := &cobra.Command{
		Use:   "create <名称>",
		Short: "新建收藏夹",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			id, err := a.client(cred).CreateFavoriteFolderFull(cmd.Context(), biliapi.FavoriteFolderOptions{
				Title: args[0], Intro: intro, Cover: cover, Private: private,
			})
			if err != nil {
				return err
			}
			payload := actionResult("favorite_folder_create", map[string]any{
				"folder_id": id, "title": args[0], "private": private,
				"intro": intro, "cover": cover,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "📂 已创建收藏夹 #%d: %s\n", id, args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&private, "private", false, "创建为私密收藏夹")
	cmd.Flags().StringVar(&intro, "intro", "", "收藏夹简介")
	cmd.Flags().StringVar(&cover, "cover", "", "封面图 URL")
	return cmd
}

func newFavoritesEditCommand(a *App) *cobra.Command {
	var (
		title   string
		intro   string
		cover   string
		private bool
		public  bool
	)
	cmd := &cobra.Command{
		Use:   "edit <收藏夹ID>",
		Short: "修改收藏夹名称、简介、封面或可见性",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if private && public {
				return biliapi.NewError(biliapi.KindInvalidInput, "--private 与 --public 不能同时使用")
			}
			if !cmd.Flags().Changed("title") && !cmd.Flags().Changed("intro") &&
				!cmd.Flags().Changed("cover") && !private && !public {
				return biliapi.NewError(biliapi.KindInvalidInput, "请提供 --title、--intro、--cover、--private 或 --public")
			}
			id, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 64)
			if err != nil || id <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "无效的收藏夹 ID: %s", args[0])
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, err := c.FavoriteFolderInfo(ctx, id)
			if err != nil {
				return err
			}
			newTitle := info.Title
			if cmd.Flags().Changed("title") {
				newTitle = strings.TrimSpace(title)
			}
			if newTitle == "" {
				return biliapi.NewError(biliapi.KindInvalidInput, "收藏夹名称不能为空")
			}
			newIntro := info.Intro
			if cmd.Flags().Changed("intro") {
				newIntro = strings.TrimSpace(intro)
			}
			newCover := info.Cover
			if cmd.Flags().Changed("cover") {
				newCover = strings.TrimSpace(cover)
			}
			privacy := info.Privacy
			if private {
				privacy = 1
			}
			if public {
				privacy = 0
			}
			if err := c.EditFavoriteFolderFull(ctx, id, biliapi.FavoriteFolderEditOptions{
				Title: newTitle, Intro: &newIntro, Cover: &newCover, Privacy: &privacy,
			}); err != nil {
				return err
			}
			payload := actionResult("favorite_folder_edit", map[string]any{
				"folder_id": id, "title": newTitle, "intro": newIntro,
				"cover": newCover, "private": privacy == 1,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "📂 已更新收藏夹 #%d: %s\n", id, newTitle)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "新名称（留空保留原名）")
	cmd.Flags().StringVar(&intro, "intro", "", "新简介")
	cmd.Flags().StringVar(&cover, "cover", "", "新封面图 URL")
	cmd.Flags().BoolVar(&private, "private", false, "设为私密")
	cmd.Flags().BoolVar(&public, "public", false, "设为公开")
	return cmd
}

func newFavoritesDeleteCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <收藏夹ID...>",
		Short: "删除收藏夹",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ids := make([]int64, 0, len(args))
			for _, raw := range args {
				id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
				if err != nil || id <= 0 {
					return biliapi.NewError(biliapi.KindInvalidInput, "无效的收藏夹 ID: %s", raw)
				}
				ids = append(ids, id)
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm(fmt.Sprintf("确认删除收藏夹 %v 吗？收藏夹内的视频不会被删除。", ids))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := a.client(cred).DeleteFavoriteFolders(cmd.Context(), ids); err != nil {
				return err
			}
			payload := actionResult("favorite_folder_delete", map[string]any{"folder_ids": ids})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🗑️ 已删除收藏夹: %v\n", ids)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newFavoritesInfoCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "info <收藏夹ID>",
		Short: "查看收藏夹元数据",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			info, err := a.client(cred).FavoriteFolderInfo(cmd.Context(), id)
			if err != nil {
				return err
			}
			p := normalizeFavoriteFolderInfo(info)
			if emitted, err := a.emit(p); emitted {
				return err
			}
			visibility := "公开"
			if p.Privacy == 1 {
				visibility = "私密"
			}
			if p.Default {
				visibility += " / 默认"
			}
			pairs := [][2]string{
				{"ID", strconv.FormatInt(p.ID, 10)},
				{"名称", p.Title},
				{"可见性", visibility},
				{"视频数", strconv.Itoa(p.MediaCount)},
				{"创建者", fmt.Sprintf("%s (UID: %d)", p.UpperName, p.Mid)},
				{"简介", p.Intro},
				{"封面", p.Cover},
				{"收藏", formatCount(p.Collect)},
				{"播放", formatCount(p.Play)},
				{"点赞", formatCount(p.ThumbUp)},
				{"分享", formatCount(p.Share)},
				{"创建时间", p.CTime},
				{"更新时间", p.MTime},
			}
			a.printKeyValue("📂 收藏夹信息", pairs)
			return nil
		},
	}
}

func newFavoritesIDsCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "ids <收藏夹ID>",
		Short: "列出收藏夹内所有内容的 ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			refs, err := a.client(cred).FavoriteResourceIDs(cmd.Context(), id)
			if err != nil {
				return err
			}
			items := make([]favoriteResourcePayload, 0, len(refs))
			for _, r := range refs {
				items = append(items, normalizeFavoriteResource(r))
			}
			if emitted, err := a.emit(items); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "收藏夹为空")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, r := range items {
				if i >= 100 {
					break
				}
				rows = append(rows, []string{
					strconv.Itoa(i + 1), strconv.FormatInt(r.ID, 10), r.BVID, strconv.Itoa(r.Type),
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("📂 收藏夹 #%d 内容 ID（共 %d 个）", id, len(items)),
				Headers:    []string{"#", "ID", "BVID", "类型"},
				Rows:       rows,
				RightAlign: []int{1, 4},
			})
			if len(items) > 100 {
				fmt.Fprintf(a.Out, "\n仅显示前 100 个，完整列表请使用 --json/--yaml。\n")
			}
			return nil
		},
	}
}

func newFavoritesCollectedCommand(a *App) *cobra.Command {
	var (
		page = 1
		max  = 20
	)
	cmd := &cobra.Command{
		Use:   "collected",
		Short: "查看我收藏（别人创建）的收藏夹",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 || max < 1 || max > 70 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0，--max 范围为 1-70")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			uid, err := c.SelfUID(ctx)
			if err != nil {
				return err
			}
			result, err := c.CollectedFavoriteFolders(ctx, uid, page, max)
			if err != nil {
				return err
			}
			items := make([]collectedFolderPayload, 0, len(result.Items))
			for _, f := range result.Items {
				items = append(items, normalizeCollectedFolder(f))
			}
			if emitted, err := a.emit(map[string]any{
				"page": page, "total": result.Total, "items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "暂无收藏的收藏夹")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, f := range items {
				privacy := "公开"
				if f.Privacy == 1 {
					privacy = "私密"
				}
				rows = append(rows, []string{
					strconv.Itoa((page-1)*max + i + 1),
					strconv.FormatInt(f.ID, 10),
					truncate(f.Title, 20),
					truncate(f.UpperName, 12),
					strconv.Itoa(f.MediaCount),
					privacy,
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("📂 收藏的收藏夹  (第 %d 页)", page),
				Headers:    []string{"#", "ID", "名称", "创建者", "视频数", "可见性"},
				Rows:       rows,
				RightAlign: []int{5},
			})
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&max, "max", "n", 20, "每页数量（1-70）")
	return cmd
}

func parseFolderID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, biliapi.NewError(biliapi.KindInvalidInput, "无效的收藏夹 ID: %s", raw)
	}
	return id, nil
}

func newFavoritesAddCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "add <收藏夹ID> <BV号或URL...>",
		Short: "批量添加视频到收藏夹",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			folderID, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			refs, bvids, err := a.resolveFavoriteRefs(ctx, c, args[1:], true)
			if err != nil {
				return err
			}
			skipped := 0
			for _, ref := range refs {
				if err := c.FavoriteVideo(ctx, ref.ID, folderID, false); err != nil {
					if biliapi.UpstreamCode(err) == 11201 {
						skipped++
						continue
					}
					return err
				}
			}
			payload := actionResult("favorite_resource_add", map[string]any{
				"folder_id": folderID, "bvids": bvids, "aids": favoriteRefIDs(refs),
				"resources": favoriteResourcePayloads(refs), "skipped": skipped,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "📂 已添加 %d 个视频到收藏夹 #%d", len(refs)-skipped, folderID)
			if skipped > 0 {
				fmt.Fprintf(a.Out, "（%d 个已存在，已跳过）", skipped)
			}
			fmt.Fprintln(a.Out)
			return nil
		},
	}
}

func newFavoritesRemoveCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove <收藏夹ID> <BV号或URL...>",
		Short: "从收藏夹批量移除视频",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			folderID, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			refs, bvids, err := a.resolveFavoriteRefs(ctx, c, args[1:], false)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm(fmt.Sprintf("确认从收藏夹 #%d 移除 %d 个视频？", folderID, len(refs)))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := c.BatchDeleteFavoriteResources(ctx, folderID, refs); err != nil {
				return err
			}
			payload := actionResult("favorite_resource_delete", map[string]any{
				"folder_id": folderID, "bvids": bvids, "aids": favoriteRefIDs(refs),
				"resources": favoriteResourcePayloads(refs),
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🗑️ 已从收藏夹 #%d 移除 %d 个视频\n", folderID, len(refs))
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func (a *App) resolveFavoriteRefs(ctx context.Context, c *biliapi.Client, inputs []string, videosOnly bool) ([]biliapi.FavoriteResourceRef, []string, error) {
	refs := make([]biliapi.FavoriteResourceRef, 0, len(inputs))
	bvids := make([]string, 0, len(inputs))
	seen := map[string]bool{}
	addRef := func(ref biliapi.FavoriteResourceRef, bvid string) error {
		if videosOnly && ref.Type != 2 {
			return biliapi.NewError(biliapi.KindInvalidInput, "该操作只支持视频内容，收到类型 %d", ref.Type)
		}
		key := strconv.FormatInt(ref.ID, 10) + ":" + strconv.Itoa(ref.Type)
		if seen[key] {
			return nil
		}
		seen[key] = true
		refs = append(refs, ref)
		bvids = append(bvids, bvid)
		return nil
	}
	for _, input := range inputs {
		raw := strings.TrimSpace(input)
		if raw == "" {
			continue
		}
		// Explicit {id}:{type} form, e.g. 123:2, 456:12, 789:21.
		if left, right, ok := strings.Cut(raw, ":"); ok {
			id, err1 := strconv.ParseInt(strings.TrimSpace(left), 10, 64)
			typ, err2 := strconv.Atoi(strings.TrimSpace(right))
			if err1 == nil && err2 == nil && id > 0 && typ > 0 {
				if err := addRef(biliapi.FavoriteResourceRef{ID: id, Type: typ}, ""); err != nil {
					return nil, nil, err
				}
				continue
			}
		}
		// Bare numeric input is treated as a video aid.
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			if err := addRef(biliapi.FavoriteResourceRef{ID: id, Type: 2}, ""); err != nil {
				return nil, nil, err
			}
			continue
		}
		// av number: no metadata request needed.
		if aid, ok := biliapi.ExtractAID(raw); ok {
			if err := addRef(biliapi.FavoriteResourceRef{ID: aid, Type: 2}, ""); err != nil {
				return nil, nil, err
			}
			continue
		}
		info, bvid, err := a.resolveVideoInfo(ctx, c, raw)
		if err != nil {
			return nil, nil, err
		}
		if info.AID <= 0 {
			return nil, nil, biliapi.NewError(biliapi.KindUpstream, "稿件缺少 aid: %s", bvid)
		}
		if err := addRef(biliapi.FavoriteResourceRef{ID: info.AID, Type: 2, BVID: bvid}, bvid); err != nil {
			return nil, nil, err
		}
	}
	return refs, bvids, nil
}

func favoriteResourcePayloads(refs []biliapi.FavoriteResourceRef) []favoriteResourcePayload {
	out := make([]favoriteResourcePayload, 0, len(refs))
	for _, r := range refs {
		out = append(out, normalizeFavoriteResource(r))
	}
	return out
}

func favoriteRefIDs(refs []biliapi.FavoriteResourceRef) []int64 {
	ids := make([]int64, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.ID)
	}
	return ids
}

func newFavoritesCleanCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "clean <收藏夹ID>",
		Short: "清理收藏夹中的失效内容",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folderID, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm(fmt.Sprintf("确认清理收藏夹 #%d 中的失效内容？", folderID))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := a.client(cred).CleanFavoriteFolder(cmd.Context(), folderID); err != nil {
				return err
			}
			payload := actionResult("favorite_resource_clean", map[string]any{"folder_id": folderID})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🧹 已清理收藏夹 #%d 的失效内容\n", folderID)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newFavoritesMoveCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "move <源收藏夹ID> <目标收藏夹ID> <BV号或URL...>",
		Short: "移动视频到另一个收藏夹",
		Args:  cobra.MinimumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFavoriteTransfer(a, cmd, args, true)
		},
	}
}

func newFavoritesCopyCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "copy <源收藏夹ID> <目标收藏夹ID> <BV号或URL...>",
		Short: "复制视频到另一个收藏夹",
		Args:  cobra.MinimumNArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFavoriteTransfer(a, cmd, args, false)
		},
	}
}

func runFavoriteTransfer(a *App, cmd *cobra.Command, args []string, move bool) error {
	srcID, err := parseFolderID(args[0])
	if err != nil {
		return err
	}
	dstID, err := parseFolderID(args[1])
	if err != nil {
		return err
	}
	cred, err := a.requireLogin(true)
	if err != nil {
		return err
	}
	c := a.client(cred)
	ctx := cmd.Context()
	refs, bvids, err := a.resolveFavoriteRefs(ctx, c, args[2:], false)
	if err != nil {
		return err
	}
	action := "favorite_resource_copy"
	if move {
		action = "favorite_resource_move"
		err = c.MoveFavoriteResources(ctx, srcID, dstID, refs)
	} else {
		err = c.CopyFavoriteResources(ctx, srcID, dstID, refs)
	}
	if err != nil {
		return err
	}
	payload := actionResult(action, map[string]any{
		"src_folder_id": srcID, "dst_folder_id": dstID,
		"bvids": bvids, "aids": favoriteRefIDs(refs),
		"resources": favoriteResourcePayloads(refs),
	})
	if emitted, err := a.emit(payload); emitted {
		return err
	}
	verb := "复制"
	if move {
		verb = "移动"
	}
	fmt.Fprintf(a.Out, "📂 已%s %d 个视频到收藏夹 #%d\n", verb, len(refs), dstID)
	return nil
}
