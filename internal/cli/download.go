package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

type downloadOptions struct {
	output      string
	limitRate   string
	since       string
	until       string
	include     string
	exclude     string
	minDuration string
	maxDuration string
	max         int
	force       bool
	dryRun      bool
	collection  bool
	cover       bool
	interval    time.Duration
}

type downloadItem struct {
	BVID     string
	Title    string
	PubTime  int64
	Duration int
	CID      int64
	Page     int
	Cover    string
	Info     *biliapi.VideoDetail
}

type downloadFilter struct {
	since       int64
	until       int64
	include     *regexp.Regexp
	exclude     *regexp.Regexp
	minDuration time.Duration
	maxDuration time.Duration
	max         int
}

func newDownloadCommand(a *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "download",
		Short: "下载视频、收藏夹、合集或 UP 主全部视频",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newDownloadVideoCommand(a),
		newDownloadFavoritesCommand(a),
		newDownloadUpCommand(a),
		newDownloadSeasonCommand(a),
	)
	return cmd
}

func addDownloadFlags(cmd *cobra.Command, o *downloadOptions) {
	cmd.Flags().StringVarP(&o.output, "output", "o", "./downloads", "输出根目录")
	cmd.Flags().StringVar(&o.limitRate, "limit-rate", "0", "下载限速，如 500K、2M；0 为不限速")
	cmd.Flags().StringVar(&o.since, "since", "", "只下载该日期之后发布的视频（YYYY-MM-DD）")
	cmd.Flags().StringVar(&o.until, "until", "", "只下载该日期之前发布的视频（YYYY-MM-DD）")
	cmd.Flags().StringVar(&o.include, "include", "", "标题包含该正则时才下载")
	cmd.Flags().StringVar(&o.exclude, "exclude", "", "标题匹配该正则时跳过")
	cmd.Flags().StringVar(&o.minDuration, "min-duration", "", "只下载时长不少于该值的视频，如 5m、90s、1h30m")
	cmd.Flags().StringVar(&o.maxDuration, "max-duration", "", "只下载时长不超过该值的视频，如 10m、5min")
	cmd.Flags().IntVarP(&o.max, "max", "n", 0, "最多下载数量；0 为全部")
	cmd.Flags().BoolVar(&o.force, "force", false, "强制重新下载，忽略增量状态")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "只列出将下载的内容，不实际下载")
	cmd.Flags().BoolVar(&o.cover, "cover", false, "同时下载视频封面")
	cmd.Flags().DurationVar(&o.interval, "interval", 0, "每个视频之间的等待间隔，如 60s")
}

func newDownloadVideoCommand(a *App) *cobra.Command {
	o := &downloadOptions{}
	cmd := &cobra.Command{
		Use:   "video <BV号|URL>",
		Short: "下载单个视频（可含全部分P）",
		Long:  "使用 --collection 时，下载该视频所属的整个合集。",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.credential(modeRead)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, bvid, err := a.resolveVideoInfo(ctx, c, args[0])
			if err != nil {
				return err
			}
			root := expandHome(o.output)
			if o.collection {
				season := info.UGCSeason
				if season == nil || season.ID == 0 || len(season.Sections) == 0 {
					return biliapi.NewError(biliapi.KindNotFound, "该视频不属于任何合集")
				}
				seen := map[string]bool{}
				items := make([]downloadItem, 0, season.EpCount)
				for _, sec := range season.Sections {
					for _, ep := range sec.Episodes {
						if ep.BVID == "" {
							continue
						}
						key := ep.BVID + "#" + strconv.FormatInt(ep.CID, 10)
						if seen[key] {
							continue
						}
						seen[key] = true
						items = append(items, downloadItem{
							BVID: ep.BVID, Title: ep.Title, PubTime: ep.Pubdate,
							Duration: ep.Duration, CID: ep.CID, Page: ep.Page, Cover: ep.Pic,
						})
					}
				}
				title := firstNonEmptyString(season.Title, "合集 "+strconv.FormatInt(season.ID, 10))
				dir := downloadSourceDir(root, "season", title, season.ID)
				return a.runDownload(ctx, c, "合集 "+title, root, dir, items, o)
			}
			dir := downloadSourceDir(root, "up", info.Owner.Name, info.Owner.Mid)
			items := []downloadItem{{
				BVID: bvid, Title: info.Title, PubTime: info.Pubdate,
				Duration: info.Duration, Cover: info.Pic, Info: info,
			}}
			return a.runDownload(ctx, c, "视频 "+bvid, root, dir, items, o)
		},
	}
	addDownloadFlags(cmd, o)
	cmd.Flags().BoolVar(&o.collection, "collection", false, "下载该视频所属的整个合集")
	return cmd
}

func newDownloadFavoritesCommand(a *App) *cobra.Command {
	o := &downloadOptions{}
	cmd := &cobra.Command{
		Use:   "favorites <收藏夹ID>",
		Short: "增量备份收藏夹",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folderID, err := parseFolderID(args[0])
			if err != nil {
				return err
			}
			cred, err := a.requireLogin(false)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, err := c.FavoriteFolderInfo(ctx, folderID)
			if err != nil {
				return err
			}
			var items []downloadItem
			for page := 1; page <= 500; page++ {
				result, err := c.FavoriteContentFiltered(ctx, folderID, biliapi.FavoriteContentOptions{
					Page: page, PageSize: 20, Order: "mtime",
				})
				if err != nil {
					return err
				}
				for _, m := range result.Media {
					if m.BVID == "" || m.Invalid {
						continue
					}
					pub := m.PubTime
					if pub == 0 {
						pub = m.FavTime
					}
					items = append(items, downloadItem{
						BVID: m.BVID, Title: m.Title, PubTime: pub, Duration: m.Duration, Cover: m.Cover,
					})
				}
				if !result.HasMore {
					break
				}
			}
			root := expandHome(o.output)
			dir := downloadSourceDir(root, "favorites", info.Title, folderID)
			return a.runDownload(ctx, c, fmt.Sprintf("收藏夹 %s (%d)", info.Title, folderID), root, dir, items, o)
		},
	}
	addDownloadFlags(cmd, o)
	return cmd
}

func newDownloadUpCommand(a *App) *cobra.Command {
	o := &downloadOptions{}
	cmd := &cobra.Command{
		Use:   "up <UID|用户名>",
		Short: "下载 UP 主全部投稿",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cred, err := a.credential(modeRead)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			uid, err := a.resolveUID(ctx, args[0])
			if err != nil {
				return err
			}
			user, err := c.UserInfo(ctx, uid)
			if err != nil {
				return err
			}
			videos, err := c.UserVideos(ctx, uid, 0)
			if err != nil {
				return err
			}
			items := make([]downloadItem, 0, len(videos))
			for _, v := range videos {
				items = append(items, downloadItem{
					BVID: v.BVID, Title: v.Title, PubTime: v.Created, Duration: v.Duration, Cover: v.Pic,
				})
			}
			root := expandHome(o.output)
			dir := downloadSourceDir(root, "up", user.Name, uid)
			return a.runDownload(ctx, c, fmt.Sprintf("UP %s (%d)", user.Name, uid), root, dir, items, o)
		},
	}
	addDownloadFlags(cmd, o)
	return cmd
}

var seasonURLPattern = regexp.MustCompile(`space\.bilibili\.com/(\d+)/lists/(\d+)`)

func newDownloadSeasonCommand(a *App) *cobra.Command {
	o := &downloadOptions{}
	var up int64
	cmd := &cobra.Command{
		Use:   "season <合集ID|合集URL>",
		Short: "下载 UP 主的合集",
		Long:  "合集 URL 形如 https://space.bilibili.com/<UID>/lists/<合集ID>；只传 ID 时需要 --up。",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mid, seasonID, err := parseSeasonRef(args[0], up)
			if err != nil {
				return err
			}
			cred, err := a.credential(modeRead)
			if err != nil {
				return err
			}
			c := a.client(cred)
			ctx := cmd.Context()
			info, videos, err := c.Season(ctx, mid, seasonID, 0)
			if err != nil {
				return err
			}
			items := make([]downloadItem, 0, len(videos))
			for _, v := range videos {
				items = append(items, downloadItem{
					BVID: v.BVID, Title: v.Title, PubTime: v.Created, Duration: v.Duration, Cover: v.Pic,
				})
			}
			root := expandHome(o.output)
			dir := downloadSourceDir(root, "season", info.Title, seasonID)
			return a.runDownload(ctx, c, fmt.Sprintf("合集 %s (%d)", info.Title, seasonID), root, dir, items, o)
		},
	}
	addDownloadFlags(cmd, o)
	cmd.Flags().Int64Var(&up, "up", 0, "合集所属 UP 主 UID")
	return cmd
}

func parseSeasonRef(raw string, up int64) (int64, int64, error) {
	raw = strings.TrimSpace(raw)
	if m := seasonURLPattern.FindStringSubmatch(raw); len(m) == 3 {
		mid, err1 := strconv.ParseInt(m[1], 10, 64)
		sid, err2 := strconv.ParseInt(m[2], 10, 64)
		if err1 == nil && err2 == nil && mid > 0 && sid > 0 {
			return mid, sid, nil
		}
	}
	if sid, err := strconv.ParseInt(raw, 10, 64); err == nil && sid > 0 {
		if up <= 0 {
			return 0, 0, biliapi.NewError(biliapi.KindInvalidInput, "只传合集 ID 时需要 --up <UID>，或直接使用合集 URL")
		}
		return up, sid, nil
	}
	return 0, 0, biliapi.NewError(biliapi.KindInvalidInput, "无法解析合集: %s", raw)
}

func newDownloadFilter(o *downloadOptions) (*downloadFilter, error) {
	f := &downloadFilter{max: o.max}
	if f.max < 0 {
		return nil, biliapi.NewError(biliapi.KindInvalidInput, "--max 不能为负数")
	}
	if strings.TrimSpace(o.since) != "" {
		t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(o.since), time.Local)
		if err != nil {
			return nil, biliapi.NewError(biliapi.KindInvalidInput, "--since 日期格式应为 YYYY-MM-DD")
		}
		f.since = t.Unix()
	}
	if strings.TrimSpace(o.until) != "" {
		t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(o.until), time.Local)
		if err != nil {
			return nil, biliapi.NewError(biliapi.KindInvalidInput, "--until 日期格式应为 YYYY-MM-DD")
		}
		f.until = t.Add(24*time.Hour - time.Second).Unix()
	}
	if f.since > 0 && f.until > 0 && f.since > f.until {
		return nil, biliapi.NewError(biliapi.KindInvalidInput, "--since 不能晚于 --until")
	}
	if strings.TrimSpace(o.include) != "" {
		re, err := regexp.Compile(o.include)
		if err != nil {
			return nil, biliapi.NewError(biliapi.KindInvalidInput, "--include 正则无效: %v", err)
		}
		f.include = re
	}
	if strings.TrimSpace(o.exclude) != "" {
		re, err := regexp.Compile(o.exclude)
		if err != nil {
			return nil, biliapi.NewError(biliapi.KindInvalidInput, "--exclude 正则无效: %v", err)
		}
		f.exclude = re
	}
	if strings.TrimSpace(o.minDuration) != "" {
		d, err := parseDurationFilter("--min-duration", o.minDuration)
		if err != nil {
			return nil, err
		}
		f.minDuration = d
	}
	if strings.TrimSpace(o.maxDuration) != "" {
		d, err := parseDurationFilter("--max-duration", o.maxDuration)
		if err != nil {
			return nil, err
		}
		f.maxDuration = d
	}
	if f.minDuration > 0 && f.maxDuration > 0 && f.minDuration > f.maxDuration {
		return nil, biliapi.NewError(biliapi.KindInvalidInput, "--min-duration 不能大于 --max-duration")
	}
	return f, nil
}

func parseDurationFilter(flag, raw string) (time.Duration, error) {
	original := strings.TrimSpace(raw)
	normalized := strings.ToLower(original)
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.NewReplacer(
		"minutes", "m", "minute", "m", "mins", "m", "min", "m",
		"hours", "h", "hour", "h", "hrs", "h", "hr", "h",
		"seconds", "s", "second", "s", "secs", "s", "sec", "s",
	).Replace(normalized)
	d, err := time.ParseDuration(normalized)
	if err != nil || d < 0 {
		return 0, biliapi.NewError(biliapi.KindInvalidInput,
			"%s 时长格式无效: %s（示例：90s、10m、1h30m、10min）", flag, original)
	}
	return d, nil
}

func (f *downloadFilter) apply(items []downloadItem) []downloadItem {
	out := make([]downloadItem, 0, len(items))
	for _, item := range items {
		if item.BVID == "" {
			continue
		}
		if f.since > 0 || f.until > 0 {
			if item.PubTime <= 0 {
				continue
			}
			if f.since > 0 && item.PubTime < f.since {
				continue
			}
			if f.until > 0 && item.PubTime > f.until {
				continue
			}
		}
		if f.minDuration > 0 || f.maxDuration > 0 {
			if item.Duration <= 0 {
				continue
			}
			d := time.Duration(item.Duration) * time.Second
			if f.minDuration > 0 && d < f.minDuration {
				continue
			}
			if f.maxDuration > 0 && d > f.maxDuration {
				continue
			}
		}
		title := stripHTML(item.Title)
		if f.include != nil && !f.include.MatchString(title) {
			continue
		}
		if f.exclude != nil && f.exclude.MatchString(title) {
			continue
		}
		out = append(out, item)
		if f.max > 0 && len(out) >= f.max {
			break
		}
	}
	return out
}

func (a *App) runDownload(ctx context.Context, c *biliapi.Client, source, root, dir string, items []downloadItem, opts *downloadOptions) error {
	filter, err := newDownloadFilter(opts)
	if err != nil {
		return err
	}
	if opts.interval < 0 {
		return biliapi.NewError(biliapi.KindInvalidInput, "--interval 不能为负数")
	}
	selected := filter.apply(items)
	state := loadDownloadState(root)
	completed := state.completedFor(root, dir)
	runner, err := newDownloadRunner(a, c, opts.limitRate)
	if err != nil {
		return err
	}

	var (
		toDownload []downloadItem
		preSkipped int
	)
	for _, item := range selected {
		if !opts.force {
			key := item.BVID
			if item.CID > 0 && item.Page > 1 {
				key = downloadKey(item.BVID, item.Page, true)
			}
			// A video with known multi-P state must be inspected part by part.
			hasParts := false
			if item.CID == 0 {
				prefix := item.BVID + "#"
				for k := range completed {
					if !strings.HasPrefix(k, prefix) {
						continue
					}
					// Ignore the cover key (bvid#cover); only numeric part
					// suffixes mean this video was downloaded as multi-P.
					if _, err := strconv.Atoi(strings.TrimPrefix(k, prefix)); err == nil {
						hasParts = true
						break
					}
				}
			}
			if opts.cover {
				coverURL := item.Cover
				if coverURL == "" && item.Info != nil {
					coverURL = item.Info.Pic
				}
				if coverURL != "" && findExistingCover(dir, item.BVID) == "" {
					hasParts = true
				}
			}
			if !hasParts {
				if file := completed[key]; file != "" {
					if fileExists(filepath.Join(dir, file)) {
						preSkipped++
						continue
					}
					delete(completed, key)
				}
			}
		}
		toDownload = append(toDownload, item)
	}

	if opts.dryRun {
		return a.emitDownloadDryRun(source, dir, selected, toDownload, preSkipped, opts)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return biliapi.NewError(biliapi.KindInternal, "创建输出目录失败: %v", err)
	}
	fmt.Fprintf(a.Err, "📥 %s\n输出目录: %s\n匹配 %d 个，已跳过 %d 个，待下载 %d 个\n",
		source, dir, len(selected), preSkipped, len(toDownload))
	files := make([]string, 0)
	covers := make([]string, 0)
	failures := make([]map[string]string, 0)
	unavailable := make([]map[string]string, 0)
	skipped := preSkipped
	for idx, item := range toDownload {
		runner.setBatch(idx+1, len(toDownload))
		batch := batchProgressPrefix(idx+1, len(toDownload))
		fmt.Fprintf(a.Err, "%s▶ %s  %s\n", batch, item.BVID, item.Title)
		got, gotCovers, partSkipped, err := runner.downloadVideo(ctx, item, root, dir, state, opts)
		skipped += partSkipped
		files = append(files, got...)
		covers = append(covers, gotCovers...)
		if a.Format == "" {
			for _, f := range got {
				fmt.Fprintf(a.Out, "✅ %s\n", f)
			}
			for _, c := range gotCovers {
				fmt.Fprintf(a.Out, "🖼️ %s\n", c)
			}
		}
		if err != nil {
			if biliapi.IsKind(err, biliapi.KindPermissionDenied) {
				unavailable = append(unavailable, map[string]string{"bvid": item.BVID, "error": err.Error()})
				fmt.Fprintf(a.Err, "%s⏭️ %s: %v（已跳过）\n", batch, item.BVID, err)
			} else {
				failures = append(failures, map[string]string{"bvid": item.BVID, "error": err.Error()})
				fmt.Fprintf(a.Err, "%s❌ %s: %v\n", batch, item.BVID, err)
			}
			if ctx.Err() != nil {
				return biliapi.NewError(biliapi.KindNetwork, "下载已取消")
			}
		}
		// Only throttle after an actual video download. Re-runs where
		// everything is skipped should finish immediately.
		if idx < len(toDownload)-1 && opts.interval > 0 && len(got) > 0 {
			fmt.Fprintf(a.Err, "%s⏳ 等待 %s 后继续下一个视频...\n", batch, opts.interval)
			timer := time.NewTimer(opts.interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return biliapi.NewError(biliapi.KindNetwork, "下载已取消")
			case <-timer.C:
			}
		}
	}
	_ = state.save(root)
	if len(failures) > 0 {
		return biliapi.NewError(biliapi.KindUpstream, "%d 个视频下载失败（详情见 stderr）", len(failures))
	}
	payload := map[string]any{
		"source":      source,
		"output_dir":  dir,
		"selected":    len(selected),
		"downloaded":  files,
		"covers":      covers,
		"skipped":     skipped,
		"unavailable": unavailable,
		"failed":      failures,
	}
	if emitted, err := a.emit(payload); emitted {
		return err
	}
	fmt.Fprintf(a.Out, "\n完成：下载 %d 个文件，跳过 %d 个，不可用 %d 个，失败 %d 个\n",
		len(files), skipped, len(unavailable), len(failures))
	return nil
}

func (a *App) emitDownloadDryRun(source, dir string, selected, toDownload []downloadItem, skipped int, opts *downloadOptions) error {
	items := make([]map[string]any, 0, len(toDownload))
	for _, item := range toDownload {
		targetPath := filepath.Join(dir, videoFilename(item.Title, item.Title, 1, false, item.BVID))
		coverURL := ""
		coverPath := ""
		if opts.cover {
			coverURL = item.Cover
			if coverURL == "" && item.Info != nil {
				coverURL = item.Info.Pic
			}
		}
		if item.CID > 0 && item.Page > 1 {
			folder := videoFolderName(item.Title, item.BVID)
			targetPath = filepath.Join(dir, folder, multiPartFilename(item.Title, item.Page, item.BVID))
			if coverURL != "" {
				coverPath = filepath.Join(dir, folder, folderCoverFilename(coverURL))
			}
		} else if coverURL != "" {
			coverPath = filepath.Join(dir, coverFilename(item.Title, item.BVID, coverURL))
		}
		entry := map[string]any{
			"bvid": item.BVID, "title": item.Title, "published_at": formatISOTimestamp(item.PubTime),
			"path": targetPath,
		}
		if coverPath != "" {
			entry["cover_path"] = coverPath
		}
		items = append(items, entry)
	}
	if emitted, err := a.emit(map[string]any{
		"dry_run": true, "source": source, "output_dir": dir,
		"selected": len(selected), "skipped": skipped, "items": items,
	}); emitted {
		return err
	}
	if len(items) == 0 {
		fmt.Fprintf(a.Out, "没有需要下载的视频（匹配 %d 个，已跳过 %d 个）\n", len(selected), skipped)
		return nil
	}
	fmt.Fprintf(a.Out, "📥 待下载（dry-run）：%d 个\n来源：%s\n输出目录：%s\n匹配 %d 个，已跳过 %d 个，待下载 %d 个\n\n",
		len(toDownload), source, dir, len(selected), skipped, len(toDownload))
	headers := []string{"#", "发布日期", "时长"}
	if opts.cover {
		headers = append(headers, "封面")
	}
	headers = append(headers, "BV号", "标题")
	rows := make([][]string, 0, len(items))
	for i, item := range toDownload {
		published := "-"
		if item.PubTime > 0 {
			published = time.Unix(item.PubTime, 0).Format("2006-01-02")
		}
		duration := "-"
		if item.Duration > 0 {
			duration = formatDuration(item.Duration)
		}
		row := []string{
			strconv.Itoa(i + 1),
			published,
			duration,
		}
		if opts.cover {
			coverURL := item.Cover
			if coverURL == "" && item.Info != nil {
				coverURL = item.Info.Pic
			}
			mark := ""
			if coverURL != "" {
				mark = "Y"
			}
			row = append(row, mark)
		}
		// Titles contain kaomoji and other East Asian ambiguous-width glyphs
		// that terminals and width libraries disagree on. Keep the title as
		// the last column so its display width cannot shift any other column.
		row = append(row, item.BVID, text.Snip(stripHTML(item.Title), 40, "…"))
		rows = append(rows, row)
	}
	a.printTable(tableOptions{
		Headers:    headers,
		Rows:       rows,
		RightAlign: []int{1, 3},
		Borderless: true,
	})
	fmt.Fprintln(a.Out, "\n单P：<标题> [BV号].mp4")
	if opts.cover {
		fmt.Fprintln(a.Out, "封面：<标题> [BV号].cover.*")
	}
	fmt.Fprintln(a.Out, "多P：<标题> [BV号]/ 子目录，内含 P1/P2... 和 cover.*")
	return nil
}
