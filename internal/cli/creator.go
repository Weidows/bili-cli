package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func newCreatorCommands(a *App) []*cobra.Command {
	return []*cobra.Command{
		newCreatorCommand(a),
		newCreatorVideosCommand(a),
		newCreatorEditCommand(a),
		newCreatorDeleteCommand(a),
		newCreatorUploadCommand(a),
	}
}

func newCreatorCommand(a *App) *cobra.Command {
	return &cobra.Command{
		Use:   "creator",
		Short: "查看创作中心数据概览",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			stats, err := a.client(cred).CreatorStats(cmd.Context())
			if err != nil {
				return err
			}
			p := normalizeCreatorStats(stats)
			if emitted, err := a.emit(map[string]any{"stats": p}); emitted {
				return err
			}
			pairs := [][2]string{
				{"总播放", formatCount(p.TotalClick)},
				{"总粉丝", formatCount(p.TotalFans)},
				{"总点赞", formatCount(p.TotalLike)},
				{"总投币", formatCount(p.TotalCoin)},
				{"总收藏", formatCount(p.TotalFav)},
				{"总分享", formatCount(p.TotalShare)},
				{"总评论", formatCount(p.TotalReply)},
				{"总弹幕", formatCount(p.TotalDM)},
				{"新增播放", formatCount(p.IncClick)},
				{"新增粉丝", formatCount(p.IncFans)},
				{"新增点赞", formatCount(p.IncLike)},
				{"新增投币", formatCount(p.IncCoin)},
				{"新增收藏", formatCount(p.IncFav)},
			}
			a.printKeyValue("🎬 创作中心数据", pairs)
			return nil
		},
	}
}

func newCreatorVideosCommand(a *App) *cobra.Command {
	var (
		page  = 1
		count = 20
	)
	cmd := &cobra.Command{
		Use:   "creator-videos",
		Short: "查看创作中心稿件列表与状态",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if page < 1 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--page 必须大于 0")
			}
			if count < 1 || count > 100 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--max 取值范围为 1-100")
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			result, err := a.client(cred).CreatorVideos(cmd.Context(), page, count)
			if err != nil {
				return err
			}
			items := make([]creatorVideoPayload, 0, len(result.Items))
			for i, v := range result.Items {
				if i >= count {
					break
				}
				items = append(items, normalizeCreatorVideo(v))
			}
			if emitted, err := a.emit(map[string]any{
				"page": page, "count": len(items), "total": result.Total, "items": items,
			}); emitted {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(a.Out, "暂无稿件")
				return nil
			}
			rows := make([][]string, 0, len(items))
			for i, v := range items {
				state := v.StateDesc
				if state == "" {
					state = strconv.Itoa(v.State)
				}
				rows = append(rows, []string{
					strconv.Itoa((page-1)*count + i + 1),
					v.BVID,
					truncate(v.Title, 32),
					truncate(state, 10),
					v.Duration,
					formatCount(v.Play),
					formatCount(v.Like),
				})
			}
			a.printTable(tableOptions{
				Title:      fmt.Sprintf("🎬 创作中心稿件  (共 %d, 第 %d 页)", result.Total, page),
				Headers:    []string{"#", "BV号", "标题", "状态", "时长", "播放", "点赞"},
				Rows:       rows,
				RightAlign: []int{6, 7},
			})
			if result.Total > int64(page*count) {
				fmt.Fprintf(a.Out, "\n使用 bili creator-videos --page %d 查看下一页\n", page+1)
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&page, "page", "p", 1, "页码")
	cmd.Flags().IntVarP(&count, "max", "n", 20, "显示数量（1-100）")
	return cmd
}

func newCreatorEditCommand(a *App) *cobra.Command {
	var (
		title    string
		desc     string
		tag      string
		filename string
		fromJSON string
		tid      int64
		dryRun   bool
	)
	cmd := &cobra.Command{
		Use:   "creator-edit <BV号或URL>",
		Short: "编辑稿件标题、简介、标签、分区",
		Long: `默认保留原稿件的版权、转载、可见性等设置，只覆盖显式传入的字段。
多P稿件或需要精确控制全部字段时，使用 --from-json 传入完整编辑 payload。
--dry-run 只打印将要提交的 JSON，不发送请求。
如果服务端提示参数错误，通常需要 --filename 提供原视频存储文件名（可从创作中心编辑页的网络请求中获取）。`,
		Args: cobra.ExactArgs(1),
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
			payload := map[string]any{}
			if strings.TrimSpace(fromJSON) != "" {
				b, err := os.ReadFile(fromJSON)
				if err != nil {
					return biliapi.NewError(biliapi.KindInvalidInput, "读取 JSON 文件失败: %v", err).Wrap(err)
				}
				if err := json.Unmarshal(b, &payload); err != nil {
					return biliapi.NewError(biliapi.KindInvalidInput, "解析 JSON 失败: %v", err).Wrap(err)
				}
				if payload == nil {
					payload = map[string]any{}
				}
			}
			if _, ok := payload["aid"]; !ok {
				payload["aid"] = info.AID
			}

			parts, perr := c.CreatorVideoParts(ctx, info.AID)
			if perr != nil || len(parts) == 0 {
				parts = partsFromVideoInfo(*info)
			}
			if len(parts) == 0 {
				return biliapi.NewError(biliapi.KindNotFound, "未找到稿件分P信息: %s", bvid)
			}
			if _, ok := payload["videos"]; !ok {
				if len(parts) > 1 && strings.TrimSpace(filename) == "" {
					return biliapi.NewError(biliapi.KindInvalidInput, "多P稿件需要 --from-json 提供每个分P的 filename")
				}
				videos := make([]map[string]any, 0, len(parts))
				for i, p := range parts {
					fn := ""
					if i == 0 {
						fn = strings.TrimSpace(filename)
					}
					partTitle := p.Title
					if partTitle == "" {
						partTitle = info.Title
					}
					video := map[string]any{"title": partTitle, "desc": "", "cid": p.CID}
					if fn != "" {
						video["filename"] = fn
					}
					videos = append(videos, video)
				}
				payload["videos"] = videos
			}

			archive, aerr := c.CreatorArchive(ctx, info.AID)
			if aerr != nil {
				a.logf("未获取到创作中心稿件详情，使用公开信息: %v", aerr)
			}
			setDefault := func(key string, value any) {
				if _, ok := payload[key]; !ok {
					payload[key] = value
				}
			}
			setDefault("title", info.Title)
			setDefault("desc", info.Desc)
			tidValue := info.TID
			if archive != nil && archive.TID != 0 {
				tidValue = int64(archive.TID)
			}
			setDefault("tid", tidValue)
			tagValue := ""
			if archive != nil {
				tagValue = archive.Tag
			}
			if tagValue == "" {
				tags, _ := c.VideoTags(ctx, bvid)
				names := make([]string, 0, len(tags))
				for _, t := range tags {
					if t.Name != "" {
						names = append(names, t.Name)
					}
				}
				tagValue = strings.Join(names, ",")
			}
			setDefault("tag", tagValue)
			copyright := info.Copyright
			noReprint := 1
			descFormatID := 9999
			dynamic := ""
			interactive := 0
			isOnlySelf := 0
			cover := info.Pic
			cover43 := ""
			var humanType2 int64
			recreate := -1
			isDolby := 0
			lossless := 0
			if archive != nil {
				if archive.Copyright != 0 {
					copyright = int64(archive.Copyright)
				}
				noReprint = archive.NoReprint
				if archive.DescFormatID != 0 {
					descFormatID = archive.DescFormatID
				}
				dynamic = archive.Dynamic
				interactive = archive.Interactive
				isOnlySelf = archive.IsOnlySelf
				if archive.Cover != "" {
					cover = archive.Cover
				}
				cover43 = archive.Cover43
				humanType2 = archive.HumanType2
				recreate = archive.Recreate
				if recreate == 0 {
					recreate = -1
				}
				isDolby = archive.IsDolby
				lossless = archive.LosslessMusic
			}
			if copyright != 1 && copyright != 2 {
				copyright = 1
			}
			setDefault("copyright", copyright)
			setDefault("no_reprint", noReprint)
			setDefault("desc_format_id", descFormatID)
			setDefault("dynamic", dynamic)
			setDefault("interactive", interactive)
			setDefault("act_reserve_create", 0)
			setDefault("no_disturbance", 0)
			setDefault("is_only_self", isOnlySelf)
			setDefault("cover", cover)
			setDefault("cover43", cover43)
			setDefault("human_type2", humanType2)
			setDefault("recreate", recreate)
			setDefault("dolby", isDolby)
			setDefault("lossless_music", lossless)
			setDefault("subtitle", map[string]any{"open": 0, "lan": ""})
			setDefault("up_selection_reply", false)
			setDefault("up_close_reply", false)
			setDefault("up_close_danmu", false)
			setDefault("web_os", 1)

			if cmd.Flags().Changed("title") {
				if strings.TrimSpace(title) == "" {
					return biliapi.NewError(biliapi.KindInvalidInput, "标题不能为空")
				}
				payload["title"] = strings.TrimSpace(title)
			}
			if cmd.Flags().Changed("desc") {
				payload["desc"] = strings.TrimSpace(desc)
			}
			if cmd.Flags().Changed("tag") {
				if strings.TrimSpace(tag) == "" {
					return biliapi.NewError(biliapi.KindInvalidInput, "标签不能为空")
				}
				payload["tag"] = strings.TrimSpace(tag)
			}
			if cmd.Flags().Changed("tid") {
				if tid <= 0 {
					return biliapi.NewError(biliapi.KindInvalidInput, "--tid 必须大于 0")
				}
				payload["tid"] = tid
			}

			if firstPayloadFilename(payload) == "" {
				fmt.Fprintln(a.Err, "提示: 编辑 payload 中 filename 为空；若服务端返回参数错误，请用 --filename 或 --from-json 提供原视频存储名。")
			}
			if dryRun {
				if emitted, err := a.emit(map[string]any{"dry_run": true, "payload": payload}); emitted {
					return err
				}
				b, err := json.MarshalIndent(payload, "", "  ")
				if err != nil {
					return err
				}
				fmt.Fprintln(a.Out, string(b))
				fmt.Fprintln(a.Err, "（dry-run，未提交；csrf 由客户端自动添加）")
				return nil
			}
			aid, outBVID, err := c.EditCreatorVideo(ctx, payload)
			if err != nil {
				return err
			}
			titleOut, _ := payload["title"].(string)
			result := actionResult("creator_edit", map[string]any{
				"aid": aid, "bvid": outBVID, "title": titleOut,
			})
			if emitted, err := a.emit(result); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "✅ 已提交稿件修改: %s\n", outBVID)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "新标题")
	cmd.Flags().StringVar(&desc, "desc", "", "新简介")
	cmd.Flags().StringVar(&tag, "tag", "", "新标签（逗号分隔）")
	cmd.Flags().Int64Var(&tid, "tid", 0, "新分区 tid")
	cmd.Flags().StringVar(&filename, "filename", "", "原视频存储文件名（单P稿件可选）")
	cmd.Flags().StringVar(&fromJSON, "from-json", "", "完整编辑 payload JSON 文件")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只打印 payload，不提交")
	return cmd
}

func partsFromVideoInfo(info biliapi.VideoDetail) []biliapi.CreatorVideoPart {
	out := make([]biliapi.CreatorVideoPart, 0, len(info.Pages))
	for _, p := range info.Pages {
		out = append(out, biliapi.CreatorVideoPart{
			CID: p.CID, Index: p.Page, Title: p.Part, Duration: p.Duration,
		})
	}
	if len(out) == 0 && info.CID != 0 {
		out = append(out, biliapi.CreatorVideoPart{CID: info.CID, Index: 1, Title: info.Title, Duration: info.Duration})
	}
	return out
}

func newCreatorDeleteCommand(a *App) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "creator-delete <BV号或URL>",
		Short: "删除稿件",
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
				ok, cerr := a.confirm(fmt.Sprintf("确认删除稿件 %s（aid=%d）？此操作不可恢复。", bvid, info.AID))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消操作")
					return nil
				}
			}
			if err := c.DeleteCreatorVideo(ctx, info.AID); err != nil {
				return err
			}
			result := actionResult("creator_delete", map[string]any{
				"aid": info.AID, "bvid": bvid,
			})
			if emitted, err := a.emit(result); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "🗑️ 已删除稿件: %s\n", bvid)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func newCreatorUploadCommand(a *App) *cobra.Command {
	var (
		title       string
		desc        string
		tag         string
		dynamic     string
		tid         int64
		copyright   int
		private     bool
		noReprint   bool
		pushDynamic bool
		yes         bool
	)
	cmd := &cobra.Command{
		Use:   "creator-upload <文件路径>",
		Short: "投稿本地视频文件",
		Long: `上传本地视频文件并提交稿件。标题和标签必填，封面由 B 站自动截取。
投稿为公开操作，交互式终端会要求确认；非交互环境必须加 --yes。`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(title) == "" || strings.TrimSpace(tag) == "" {
				return biliapi.NewError(biliapi.KindInvalidInput, "--title 和 --tag 为必填项")
			}
			if copyright != 1 && copyright != 2 {
				return biliapi.NewError(biliapi.KindInvalidInput, "--copyright 只能是 1（自制）或 2（转载）")
			}
			cred, err := a.requireLogin(true)
			if err != nil {
				return err
			}
			if !yes {
				ok, cerr := a.confirm(fmt.Sprintf("确认投稿视频《%s》？这会发布到 B 站。", title))
				if cerr != nil {
					return cerr
				}
				if !ok {
					fmt.Fprintln(a.Out, "已取消投稿")
					return nil
				}
			}
			noReprintValue := 1
			if noReprint {
				noReprintValue = 0
			}
			isOnlySelf := 0
			if private {
				isOnlySelf = 1
			}
			noDisturbanceValue := 0
			if pushDynamic {
				noDisturbanceValue = 1
			}
			opts := biliapi.CreatorUploadOptions{
				FilePath:      args[0],
				Title:         title,
				Desc:          desc,
				Tag:           tag,
				TID:           tid,
				Copyright:     copyright,
				NoReprint:     noReprintValue,
				IsOnlySelf:    isOnlySelf,
				NoDisturbance: noDisturbanceValue,
				Dynamic:       dynamic,
			}
			lastPercent := int64(-1)
			opts.OnProgress = func(stage string, current, total int64) {
				switch stage {
				case "preupload":
					fmt.Fprintln(a.Err, "预上传...")
				case "meta":
					fmt.Fprintln(a.Err, "初始化上传...")
				case "upload":
					if total <= 0 {
						return
					}
					percent := current * 100 / total
					if isTTY(a.Err) {
						fmt.Fprintf(a.Err, "\r上传中... %d%%", percent)
					} else if percent/10 != lastPercent/10 {
						fmt.Fprintf(a.Err, "上传进度: %d%%\n", percent)
					}
					lastPercent = percent
				case "finish":
					if isTTY(a.Err) {
						fmt.Fprintln(a.Err)
					}
					fmt.Fprintln(a.Err, "合并分块...")
				case "submit":
					fmt.Fprintln(a.Err, "提交稿件...")
				}
			}
			result, err := a.client(cred).UploadCreatorVideo(cmd.Context(), opts)
			if err != nil {
				return err
			}
			payload := actionResult("creator_upload", map[string]any{
				"aid": result.AID, "bvid": result.BVID, "title": title, "file": args[0],
				"url": "https://www.bilibili.com/video/" + result.BVID,
			})
			if emitted, err := a.emit(payload); emitted {
				return err
			}
			fmt.Fprintf(a.Out, "✅ 投稿成功: %s\nhttps://www.bilibili.com/video/%s\n", result.BVID, result.BVID)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "视频标题（必填，最多 80 字）")
	cmd.Flags().StringVar(&desc, "desc", "", "视频简介（最多 2000 字）")
	cmd.Flags().StringVar(&tag, "tag", "", "视频标签（逗号分隔，最多 10 个）")
	cmd.Flags().StringVar(&dynamic, "dynamic", "", "粉丝动态文案")
	cmd.Flags().Int64Var(&tid, "tid", 21, "分区 tid（默认 21 日常）")
	cmd.Flags().IntVar(&copyright, "copyright", 1, "版权：1 自制，2 转载")
	cmd.Flags().BoolVar(&private, "private", false, "仅自己可见")
	cmd.Flags().BoolVar(&noReprint, "no-reprint", false, "禁止转载")
	cmd.Flags().BoolVar(&pushDynamic, "push-dynamic", false, "同步推送到动态")
	cmd.Flags().BoolVar(&yes, "yes", false, "跳过确认")
	return cmd
}

func firstPayloadFilename(payload map[string]any) string {
	switch videos := payload["videos"].(type) {
	case []map[string]any:
		if len(videos) > 0 {
			if s, ok := videos[0]["filename"].(string); ok {
				return s
			}
		}
	case []any:
		if len(videos) > 0 {
			if item, ok := videos[0].(map[string]any); ok {
				if s, ok := item["filename"].(string); ok {
					return s
				}
			}
		}
	}
	return ""
}
