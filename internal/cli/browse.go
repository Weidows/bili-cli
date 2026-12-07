package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func newBrowseCommands(a *App) []*cobra.Command {
	return []*cobra.Command{
		newVideoCommand(a),
		newUserCommand(a),
		newUserVideosCommand(a),
		newSearchCommand(a),
		newHotCommand(a),
		newRankCommand(a),
		newZonesCommand(a),
		newRegionCommand(a),
		newDanmakuCommand(a),
		newDynamicShowCommand(a),
	}
}

type videoFlags struct {
	subtitle         bool
	subtitleTimeline bool
	subtitleFormat   string
	comments         bool
	commentsCount    int
	ai               bool
	related          bool
	tags             bool
}

func newVideoCommand(a *App) *cobra.Command {
	f := &videoFlags{}
	cmd := &cobra.Command{
		Use:   "video <BV号或URL>",
		Short: "查看视频详情、标签、字幕、AI 总结、评论和相关推荐",
		Long:  "BV_OR_URL 可以是 BV 号、av 号、完整视频链接或 b23.tv 短链。",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runVideo(a, cmd, args[0], f)
		},
	}
	flags := cmd.Flags()
	flags.BoolVarP(&f.subtitle, "subtitle", "s", false, "显示字幕（纯文本）")
	flags.BoolVar(&f.subtitleTimeline, "subtitle-timeline", false, "显示带时间轴的字幕")
	flags.StringVar(&f.subtitleFormat, "subtitle-format", "timeline", "字幕格式：timeline 或 srt")
	flags.BoolVarP(&f.comments, "comments", "c", false, "显示热门评论")
	flags.IntVar(&f.commentsCount, "comments-count", 20, "评论数量（最多 100）")
	flags.BoolVar(&f.ai, "ai", false, "显示 AI 总结")
	flags.BoolVarP(&f.related, "related", "r", false, "显示相关推荐")
	flags.BoolVar(&f.tags, "tags", false, "显示视频标签")
	return cmd
}

func runVideo(a *App, cmd *cobra.Command, input string, f *videoFlags) error {
	ctx := cmd.Context()
	// Subtitles and AI summaries need a login; comments and related videos do
	// not, so avoid scanning browser cookies unless they are actually useful.
	needsAuth := f.subtitle || f.subtitleTimeline || f.ai
	mode := modeOptional
	if needsAuth {
		mode = modeRead
	}
	cred, err := a.credential(mode)
	if err != nil {
		return err
	}
	c := a.client(cred)

	bvid, err := c.ResolveVideo(ctx, input)
	if err != nil {
		return err
	}
	info, err := c.VideoInfo(ctx, bvid)
	if err != nil {
		return err
	}

	var (
		subItems  []biliapi.SubtitleItem
		subText   string
		subFormat = "plain"
		aiSummary string
		comments  []biliapi.Comment
		related   []biliapi.VideoDetail
		tags      []biliapi.VideoTag
		warnings  = make([]warningPayload, 0, 4)
	)
	if f.subtitleTimeline {
		subFormat = f.subtitleFormat
	}

	if f.subtitle || f.subtitleTimeline {
		tracks, needLogin, serr := c.SubtitleTracks(ctx, bvid, info.CID)
		switch {
		case serr != nil:
			warnings = append(warnings, warningPayload{Code: "subtitle_unavailable", Message: "获取字幕失败: " + serr.Error()})
		case len(tracks) == 0 && needLogin:
			warnings = append(warnings, warningPayload{Code: "subtitle_login_required", Message: "该视频字幕需要登录后获取"})
		case len(tracks) > 0:
			items, derr := c.DownloadSubtitle(ctx, tracks[0].URL)
			if derr != nil {
				warnings = append(warnings, warningPayload{Code: "subtitle_unavailable", Message: "下载字幕失败: " + derr.Error()})
			} else {
				subItems = items
				subText = subtitleText(items)
			}
		}
	}

	if f.ai {
		if cred == nil {
			warnings = append(warnings, warningPayload{Code: "ai_summary_unavailable", Message: "AI 总结需要登录后获取"})
		} else {
			ai, aerr := c.AIConclusion(ctx, bvid, info.CID, info.Owner.Mid)
			if aerr != nil {
				warnings = append(warnings, warningPayload{Code: "ai_summary_unavailable", Message: "获取 AI 总结失败: " + aerr.Error()})
			} else {
				aiSummary = ai.Summary
			}
		}
	}

	if f.comments {
		list, cerr := c.Comments(ctx, info.AID, int64(f.commentsCount))
		if len(list) > 0 {
			comments = list
		}
		if cerr != nil {
			warnings = append(warnings, warningPayload{Code: "comments_unavailable", Message: "获取评论失败: " + cerr.Error()})
		}
	}

	if f.related {
		list, rerr := c.Related(ctx, bvid)
		if rerr != nil {
			warnings = append(warnings, warningPayload{Code: "related_unavailable", Message: "获取相关推荐失败: " + rerr.Error()})
		} else {
			related = list
		}
	}

	if f.tags {
		list, terr := c.VideoTags(ctx, bvid)
		if terr != nil {
			warnings = append(warnings, warningPayload{Code: "tags_unavailable", Message: "获取视频标签失败: " + terr.Error()})
		} else {
			tags = list
		}
	}

	commentPayloads := make([]commentPayload, 0, len(comments))
	for _, cm := range comments {
		commentPayloads = append(commentPayloads, commentPayload{
			ID:         cm.ID,
			Author:     ownerPayload{ID: cm.AuthorID, Name: cm.Author},
			Message:    cm.Message,
			Like:       cm.Like,
			ReplyCount: cm.ReplyCount,
		})
	}
	relatedPayloads := make([]videoSummary, 0, len(related))
	for _, rv := range related {
		relatedPayloads = append(relatedPayloads, normalizeVideo(rv))
	}
	tagPayloads := make([]videoTagPayload, 0, len(tags))
	for _, t := range tags {
		tagPayloads = append(tagPayloads, normalizeVideoTag(t))
	}
	payload := videoCommandPayload{
		Video: normalizeVideo(*info),
		Tags:  tagPayloads,
		Subtitle: subtitlePayload{
			Available: subText != "" || len(subItems) > 0,
			Format:    subFormat,
			Text:      subText,
			Items:     normalizeSubtitleItems(subItems),
		},
		AISummary: aiSummary,
		Comments:  commentPayloads,
		Related:   relatedPayloads,
		Warnings:  warnings,
	}
	if emitted, err := a.emit(payload); emitted {
		return err
	}

	v := payload.Video
	pairs := [][2]string{
		{"BV号", v.BVID},
		{"标题", v.Title},
		{"UP主", fmt.Sprintf("%s  (UID: %s)", v.Owner.Name, v.Owner.ID)},
		{"时长", v.Duration},
		{"播放", formatCount(v.Stats.View)},
		{"弹幕", formatCount(v.Stats.Danmaku)},
		{"点赞", formatCount(v.Stats.Like)},
		{"投币", formatCount(v.Stats.Coin)},
		{"收藏", formatCount(v.Stats.Favorite)},
		{"分享", formatCount(v.Stats.Share)},
		{"链接", v.URL},
	}
	if label := categoryLabel(v.Category); label != "" {
		pairs = append(pairs, [2]string{"分区", label})
	}
	if desc := strings.TrimSpace(v.Description); desc != "" {
		pairs = append(pairs, [2]string{"简介", truncate(desc, 200)})
	}
	a.printKeyValue("📺 "+truncate(v.Title, 60), pairs)
	if f.tags {
		if len(tagPayloads) == 0 {
			fmt.Fprintln(a.Out, "🏷️  无标签")
		} else {
			names := make([]string, 0, len(tagPayloads))
			for _, t := range tagPayloads {
				if t.Name != "" {
					names = append(names, t.Name)
				}
			}
			fmt.Fprintf(a.Out, "🏷️  标签: %s\n", strings.Join(names, " · "))
		}
	}

	if f.subtitle || f.subtitleTimeline {
		fmt.Fprint(a.Out, "\n📝 字幕内容:\n")
		switch {
		case subText == "" && len(subItems) == 0:
			fmt.Fprintln(a.Out, "⚠️  无字幕（可能需要登录或视频无字幕）")
		case f.subtitleTimeline:
			fmt.Fprintln(a.Out, formatSubtitle(subItems, f.subtitleFormat))
		default:
			fmt.Fprintln(a.Out, subText)
		}
	}

	if f.ai {
		fmt.Fprint(a.Out, "\n🤖 AI 总结:\n")
		if aiSummary == "" {
			fmt.Fprintln(a.Out, "⚠️  该视频暂无 AI 总结")
		} else {
			fmt.Fprintln(a.Out, aiSummary)
		}
	}

	if f.comments {
		fmt.Fprint(a.Out, "\n💬 热门评论:\n")
		if len(comments) == 0 {
			fmt.Fprintln(a.Out, "暂无评论")
		} else {
			for i, cm := range comments {
				if i >= 10 {
					break
				}
				fmt.Fprintf(a.Out, "  %s  (👍 %s)\n", cm.Author, formatCount(cm.Like))
				fmt.Fprintf(a.Out, "  %s\n\n", truncate(strings.ReplaceAll(cm.Message, "\n", " "), 120))
			}
		}
	}

	if f.related {
		fmt.Fprintln(a.Out)
		if len(related) > 0 {
			rows := make([][]string, 0, len(related))
			for i, rv := range related {
				if i >= 10 {
					break
				}
				rows = append(rows, []string{
					strconv.Itoa(i + 1),
					rv.BVID,
					truncate(stripHTML(rv.Title), 40),
					truncate(rv.Owner.Name, 12),
					formatCount(rv.Stat.View),
				})
			}
			a.printTable(tableOptions{
				Title:      "📎 相关推荐",
				Headers:    []string{"#", "BV号", "标题", "UP主", "播放"},
				Rows:       rows,
				RightAlign: []int{5},
			})
		}
	}
	for _, w := range warnings {
		fmt.Fprintf(a.Err, "⚠️  %s\n", w.Message)
	}
	return nil
}

func newUserCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "user <UID或用户名>",
		Short: "查看 UP 主资料",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			c := a.client(cred)
			uid, err := a.resolveUID(ctx, args[0])
			if err != nil {
				return err
			}
			info, err := c.UserInfo(ctx, uid)
			if err != nil {
				return err
			}
			rel, err := c.RelationStat(ctx, uid)
			if err != nil {
				return err
			}
			payload := whoamiPayload{User: normalizeUser(info), Relation: normalizeRelation(rel)}
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			user := payload.User
			fmt.Fprintf(a.Out, "👤 %s  (UID: %s)\n", user.Name, user.ID)
			fmt.Fprintf(a.Out, "⭐ Level %d  |  👥 粉丝 %s  |  🔔 关注 %s\n",
				user.Level, formatCount(payload.Relation.Follower), formatCount(payload.Relation.Following))
			if user.Sign != "" {
				fmt.Fprintf(a.Out, "📝 %s\n", user.Sign)
			}
			return nil
		},
	}
}

func newUserVideosCommand(a *App) *cobra.Command {
	count := 10
	cmd := &cobra.Command{
		Use:   "user-videos <UID或用户名>",
		Short: "查看 UP 主的视频列表",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if count < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 必须大于 0")
			}
			ctx := cmd.Context()
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			c := a.client(cred)
			uid, err := a.resolveUID(ctx, args[0])
			if err != nil {
				return err
			}
			videos, err := c.UserVideos(ctx, uid, count)
			if err != nil {
				return err
			}
			// The recArchives fallback omits the author name; fill it in.
			needsAuthor := false
			for i := range videos {
				if videos[i].AuthorID == 0 {
					videos[i].AuthorID = uid
				}
				if videos[i].Author == "" {
					needsAuthor = true
				}
			}
			if needsAuthor {
				if info, ierr := c.UserInfo(ctx, uid); ierr == nil {
					for i := range videos {
						if videos[i].Author == "" {
							videos[i].Author = info.Name
						}
					}
				}
			}
			items := make([]videoSummary, 0, len(videos))
			for _, v := range videos {
				items = append(items, normalizeUserVideo(v))
			}
			if emitted, err := a.emit(items); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "该用户暂无视频")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, v := range items {
				rows = append(rows, []string{
					strconv.Itoa(i + 1),
					v.BVID,
					truncate(v.Title, 40),
					v.Duration,
					formatCount(v.Stats.View),
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("最新 %d 个视频", len(items)),
				Headers:    []string{"#", "BV号", "标题", "时长", "播放"},
				Rows:       rows,
				RightAlign: []int{5},
			})
			return nil
		},
	}
	cmd.Flags().IntVarP(&count, "max", "n", 10, "显示数量")
	return cmd
}

func newSearchCommand(a *App) *cobra.Command {
	var (
		searchType = "user"
		page       = 1
		count      = 20
	)
	cmd := &cobra.Command{
		Use:   "search <关键词>",
		Short: "搜索用户或视频",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if count < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 必须大于 0")
			}
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			if searchType != "user" && searchType != "video" {
				return biliapi.NewError(biliapi.KindInvalidInput, "--type 只能是 user 或 video")
			}
			ctx := cmd.Context()
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			c := a.client(cred)
			keyword := args[0]
			if searchType == "video" {
				results, err := c.SearchVideos(ctx, keyword, page)
				if err != nil {
					return err
				}
				items := make([]searchVideoPayload, 0, len(results))
				for i, v := range results {
					if i >= count {
						break
					}
					items = append(items, normalizeSearchVideo(v))
				}
				if emitted, err := a.emit(items); emitted {
					return err
				}
				if len(items) == 0 {
					fmt.Fprintf(a.Out, "未找到与 '%s' 相关的视频\n", keyword)
					return nil
				}
				rows := make([][]string, 0, len(items))
				for i, v := range items {
					rows = append(rows, []string{
						strconv.Itoa(i + 1), v.BVID, truncate(v.Title, 40),
						truncate(v.Author, 12), formatCount(v.Play), formatSearchDuration(v.Duration),
					})
				}
				a.printTable(tableOptions{
					Title:      "🔍 视频搜索: " + keyword,
					Headers:    []string{"#", "BV号", "标题", "UP主", "播放", "时长"},
					Rows:       rows,
					RightAlign: []int{5},
				})
				return nil
			}
			results, err := c.SearchUsers(ctx, keyword, page)
			if err != nil {
				return err
			}
			items := make([]searchUserPayload, 0, len(results))
			for i, u := range results {
				if i >= count {
					break
				}
				items = append(items, normalizeSearchUser(u))
			}
			if emitted, err := a.emit(items); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintf(a.Out, "未找到与 '%s' 相关的用户\n", keyword)
				return nil
			}
			rows := make([][]string, 0, len(items))
			for _, u := range items {
				rows = append(rows, []string{
					u.ID, truncate(u.Name, 20), formatCount(u.Fans),
					strconv.FormatInt(u.Videos, 10), truncate(u.Sign, 40),
				})
			}
			a.printTable(tableOptions{
				Title:      "🔍 搜索: " + keyword,
				Headers:    []string{"UID", "用户名", "粉丝", "视频数", "签名"},
				Rows:       rows,
				RightAlign: []int{3, 4},
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&searchType, "type", "user", "搜索类型：user 或 video")
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示数量")
	return cmd
}

func newHotCommand(a *App) *cobra.Command {
	var (
		page  = 1
		count = 20
	)
	cmd := &cobra.Command{
		Use:   "hot",
		Short: "查看热门视频",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatePageCount(page, count); err != nil {
				return err
			}
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			list, err := a.client(cred).HotVideos(cmd.Context(), page, count)
			if err != nil {
				return err
			}
			items := make([]videoSummary, 0, len(list))
			for i, v := range list {
				if i >= count {
					break
				}
				items = append(items, normalizeVideo(v))
			}
			if emitted, err := a.emit(map[string]any{"items": items, "page": page, "count": count}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "未获取到热门视频")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, v := range items {
				rows = append(rows, []string{
					strconv.Itoa(i + 1), v.BVID, truncate(v.Title, 36),
					truncate(v.Owner.Name, 12), formatCount(v.Stats.View), formatCount(v.Stats.Like),
				})
			}
			a.printTable(tableOptions{
				Title:      "🔥 热门视频",
				Headers:    []string{"#", "BV号", "标题", "UP主", "播放", "点赞"},
				Rows:       rows,
				RightAlign: []int{5, 6},
			})
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示数量")
	return cmd
}

func newRankCommand(a *App) *cobra.Command {
	var (
		day   = 3
		count = 20
		zone  = "0"
	)
	cmd := &cobra.Command{
		Use:   "rank",
		Short: "查看全站或分区排行榜",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if day != 3 && day != 7 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--day 只能是 3 或 7")
			}
			if err := validatePageCount(1, count); err != nil {
				return err
			}
			z, ok := biliapi.ResolveZone(zone)
			if !ok {
				return biliapi.NewError(biliapi.KindInvalidInput, "未知分区: %s（可用 bili zones 查看）", zone)
			}
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			list, err := a.client(cred).RankVideos(cmd.Context(), z.ID, day, count)
			if err != nil {
				return err
			}
			items := make([]videoSummary, 0, len(list))
			for _, v := range list {
				sv := normalizeVideo(v)
				if z.ID > 0 && sv.Category.ID == 0 {
					sv.Category = categoryPayload{ID: z.ID, Name: z.Name}
				}
				items = append(items, sv)
			}
			if emitted, err := a.emit(map[string]any{
				"items": items, "day": day, "count": count,
				"zone": z.ID, "zone_name": z.Name,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "未获取到排行榜数据")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, v := range items {
				score := "-"
				if list[i].Score > 0 {
					score = strconv.FormatFloat(list[i].Score, 'f', 0, 64)
				}
				rows = append(rows, []string{
					strconv.Itoa(i + 1), v.BVID, truncate(v.Title, 36),
					truncate(v.Owner.Name, 12), formatCount(v.Stats.View), score,
				})
			}
			title := "🏆 全站排行榜"
			if z.ID > 0 {
				title = fmt.Sprintf("🏆 %s 分区排行榜", z.Name)
			}
			a.printTable(tableOptions{
				Title:      title,
				Headers:    []string{"#", "BV号", "标题", "UP主", "播放", "综合分"},
				Rows:       rows,
				RightAlign: []int{5, 6},
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&zone, "zone", "0", "分区 ID、名称或 slug；0 为全站")
	cmd.Flags().IntVar(&day, "day", 3, "排行周期：3 或 7 天")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示数量")
	return cmd
}

func newZonesCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "zones",
		Short: "列出视频分区（tid）",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			items := make([]zonePayload, 0, len(biliapi.TopZones))
			for _, z := range biliapi.TopZones {
				items = append(items, normalizeZone(z))
			}
			if emitted, err := a.emit(items); emitted {
				return err
			}
			rows := make([][]string, 0, len(items))
			for _, z := range items {
				rows = append(rows, []string{strconv.FormatInt(z.ID, 10), z.Name, z.Slug})
			}
			a.printTable(tableOptions{
				Title:      "📚 视频分区",
				Headers:    []string{"tid", "名称", "代号"},
				Rows:       rows,
				RightAlign: []int{1},
			})
			fmt.Fprintln(a.Out, "\n提示: region / rank --zone 也接受子分区 tid。")
			return nil
		},
	}
}

func newRegionCommand(a *App) *cobra.Command {
	var (
		page  = 1
		count = 20
	)
	cmd := &cobra.Command{
		Use:   "region <分区ID或名称>",
		Short: "浏览分区最新视频",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validatePageCount(page, count); err != nil {
				return err
			}
			if count > 50 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 最多 50（分区浏览接口单页上限）")
			}
			z, ok := biliapi.ResolveZone(args[0])
			if !ok || z.ID <= 0 {
				return biliapi.NewError(biliapi.KindInvalidInput, "未知分区: %s（可用 bili zones 查看）", args[0])
			}
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			list, err := a.client(cred).ZoneVideos(cmd.Context(), z.ID, page, count)
			if err != nil {
				return err
			}
			items := make([]videoSummary, 0, len(list))
			for _, v := range list {
				items = append(items, normalizeVideo(v))
			}
			if emitted, err := a.emit(map[string]any{
				"zone": z.ID, "zone_name": z.Name, "page": page, "count": count, "items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "该分区暂无视频")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, v := range items {
				rows = append(rows, []string{
					strconv.Itoa(i + 1), v.BVID, truncate(v.Title, 36),
					truncate(v.Owner.Name, 12), v.Duration, formatCount(v.Stats.View),
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("📚 %s 分区最新视频  (第 %d 页)", z.Name, page),
				Headers:    []string{"#", "BV号", "标题", "UP主", "时长", "播放"},
				Rows:       rows,
				RightAlign: []int{6},
			})
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示数量（最多 50）")
	return cmd
}

func categoryLabel(c categoryPayload) string {
	if c.Name != "" {
		return c.Name
	}
	if c.V2Name != "" {
		return c.V2Name
	}
	if c.ID != 0 {
		return fmt.Sprintf("分区 %d", c.ID)
	}
	return ""
}

func validatePageCount(page, count int) error {
	if page < 1 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
	}
	if count < 1 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--max 必须大于 0")
	}
	if count > 100 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--max 最多 100")
	}
	return nil
}

func newDanmakuCommand(a *App) *cobra.Command {
	var (
		part = 1
		max  = 200
	)
	cmd := &cobra.Command{
		Use:   "danmaku <BV号或URL>",
		Short: "拉取视频弹幕",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if max < 1 || max > 10000 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-10000")
			}
			ctx := cmd.Context()
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			c := a.client(cred)
			info, bvid, err := a.resolveVideoInfo(ctx, c, args[0])
			if err != nil {
				return err
			}
			cid := info.CID
			if len(info.Pages) > 0 {
				if part < 1 || part > len(info.Pages) {
					return biliapi.NewError(biliapi.KindInvalidInput, "--part 超出范围：视频共 %d 个分P", len(info.Pages))
				}
				cid = info.Pages[part-1].CID
			} else if part != 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "该视频没有分P信息")
			}
			list, err := c.Danmaku(ctx, cid)
			if err != nil {
				return err
			}
			total := len(list)
			if len(list) > max {
				list = list[:max]
			}
			items := make([]danmakuItemPayload, 0, len(list))
			for _, d := range list {
				items = append(items, normalizeDanmaku(d))
			}
			if emitted, err := a.emit(map[string]any{
				"bvid": bvid, "cid": cid, "part": part,
				"total": total, "count": len(items), "items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "该视频暂无弹幕")
				return nil
			}
			fmt.Fprintf(a.Out, "💬 弹幕  cid=%d  共 %d 条（显示 %d 条）\n\n", cid, total, len(items))
			for _, d := range items {
				fmt.Fprintf(a.Out, "[%s] %s\n", d.TimeText, truncate(strings.ReplaceAll(d.Text, "\n", " "), 80))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&part, "part", 1, "分P 序号（从 1 开始）")
	cmd.Flags().IntVarP(&max, "max", "n", 200, "显示条数（1-10000）")
	return cmd
}

func newDynamicShowCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "dynamic-show <动态ID>",
		Short: "查看单条动态详情",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			if id == "" {
				return biliapi.NewError(biliapi.KindInvalidInput, "动态 ID 不能为空")
			}
			cred, err := a.credential(modeOptional)
			if err != nil {
				return err
			}
			item, err := a.client(cred).DynamicDetail(cmd.Context(), id)
			if err != nil {
				return err
			}
			p := normalizeDynamic(*item)
			if emitted, err := a.emit(map[string]any{"item": p}); emitted {
				return err
			}
			printDynamics(a, []dynamicPayload{p}, 1)
			return nil
		},
	}
}
