package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/weidows/bili-cli/internal/biliapi"
)

const downloadStateFileName = ".bili-cli-download.json"

type downloadState struct {
	Version int                             `json:"version"`
	Sources map[string]*downloadSourceState `json:"sources"`
	legacy  []string                        `json:"-"`
}

type downloadSourceState struct {
	Completed map[string]string `json:"completed"`
}

type downloadPart struct {
	CID   int64
	Page  int
	Title string
}

type downloadRunner struct {
	a             *App
	c             *biliapi.Client
	rate          int64
	ffmpeg        string
	ffmpegChecked bool

	// Batch progress shown in front of each download line, e.g. "[3/120]".
	// videoIndex/videoTotal count videos of the current batch, partIndex and
	// partTotal count the parts of the video being downloaded.
	videoIndex int
	videoTotal int
	partIndex  int
	partTotal  int
}

func newDownloadRunner(a *App, c *biliapi.Client, rateLimit string) (*downloadRunner, error) {
	rate, err := parseRateLimit(rateLimit)
	if err != nil {
		return nil, err
	}
	return &downloadRunner{a: a, c: c, rate: rate}, nil
}

// setBatch tells the runner which video of how many is being downloaded so
// every progress line carries the batch position.
func (r *downloadRunner) setBatch(index, total int) {
	r.videoIndex = index
	r.videoTotal = total
}

// batchProgressPrefix renders "[3/120]" while a batch is running; a single
// video download keeps its output unchanged.
func batchProgressPrefix(index, total int) string {
	if total <= 1 || index <= 0 {
		return ""
	}
	return fmt.Sprintf("[%d/%d] ", index, total)
}

func (r *downloadRunner) batchPrefix() string {
	return batchProgressPrefix(r.videoIndex, r.videoTotal)
}

// partPrefix renders "P2/5 " for multi-P videos, empty otherwise.
func (r *downloadRunner) partPrefix() string {
	if r.partTotal <= 1 || r.partIndex <= 0 {
		return ""
	}
	return fmt.Sprintf("P%d/%d ", r.partIndex, r.partTotal)
}

// progressPrefix combines the batch and part position, e.g. "[3/120] P2/5 ".
func (r *downloadRunner) progressPrefix() string {
	return r.batchPrefix() + r.partPrefix()
}

func stateFilePath(root string) string {
	return filepath.Join(root, downloadStateFileName)
}

func sourceStateKey(root, dir string) string {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return filepath.ToSlash(dir)
	}
	return filepath.ToSlash(rel)
}

func loadDownloadState(root string) *downloadState {
	state := &downloadState{Version: 2, Sources: map[string]*downloadSourceState{}}
	if b, err := os.ReadFile(stateFilePath(root)); err == nil {
		var raw downloadState
		if json.Unmarshal(b, &raw) == nil && raw.Sources != nil {
			state.Sources = raw.Sources
		}
	}
	state.migrateLegacy(root)
	return state
}

func (s *downloadState) completedFor(root, dir string) map[string]string {
	key := sourceStateKey(root, dir)
	src := s.Sources[key]
	if src == nil {
		src = &downloadSourceState{Completed: map[string]string{}}
		s.Sources[key] = src
	}
	if src.Completed == nil {
		src.Completed = map[string]string{}
	}
	return src.Completed
}

// migrateLegacy merges the old per-source .bili-cli-download.json files into
// the global state. The files are deleted after the global state is saved.
func (s *downloadState) migrateLegacy(root string) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		depth := 0
		if rel != "." {
			depth = len(strings.Split(filepath.ToSlash(rel), "/"))
		}
		if d.IsDir() {
			if depth >= 3 {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() != downloadStateFileName || depth < 2 {
			return nil
		}
		s.mergeLegacy(root, filepath.Dir(path), path)
		return nil
	})
}

func (s *downloadState) mergeLegacy(root, sourceDir, path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw struct {
		Completed map[string]string               `json:"completed"`
		Sources   map[string]*downloadSourceState `json:"sources"`
	}
	if json.Unmarshal(b, &raw) != nil {
		return
	}
	key := sourceStateKey(root, sourceDir)
	dest := s.Sources[key]
	if dest == nil {
		dest = &downloadSourceState{Completed: map[string]string{}}
		s.Sources[key] = dest
	}
	if dest.Completed == nil {
		dest.Completed = map[string]string{}
	}
	for k, v := range raw.Completed {
		if _, exists := dest.Completed[k]; !exists {
			dest.Completed[k] = v
		}
	}
	s.legacy = append(s.legacy, path)
}

func (s *downloadState) save(root string) error {
	s.Version = 2
	if s.Sources == nil {
		s.Sources = map[string]*downloadSourceState{}
	}
	for key, src := range s.Sources {
		if src == nil || len(src.Completed) == 0 {
			delete(s.Sources, key)
			continue
		}
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, ".bili-state-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, stateFilePath(root)); err != nil {
		return err
	}
	for _, path := range s.legacy {
		_ = os.Remove(path)
	}
	s.legacy = nil
	return nil
}

func (r *downloadRunner) downloadVideo(ctx context.Context, item downloadItem, root, dir string, state *downloadState, opts *downloadOptions) ([]string, []string, int, error) {
	var (
		title string
		parts []downloadPart
	)
	if item.CID > 0 {
		title = firstNonEmptyString(item.Title, item.BVID)
		page := item.Page
		if page <= 0 {
			page = 1
		}
		parts = []downloadPart{{CID: item.CID, Page: page, Title: item.Title}}
	} else {
		info := item.Info
		var err error
		if info == nil {
			info, err = r.c.VideoInfo(ctx, item.BVID)
			if err != nil {
				return nil, nil, 0, err
			}
		}
		title = firstNonEmptyString(info.Title, item.Title, item.BVID)
		if len(info.Pages) > 0 {
			for _, p := range info.Pages {
				parts = append(parts, downloadPart{CID: p.CID, Page: p.Page, Title: p.Part})
			}
		}
		if len(parts) == 0 && info.CID != 0 {
			parts = []downloadPart{{CID: info.CID, Page: 1, Title: title}}
		}
	}
	if len(parts) == 0 {
		return nil, nil, 0, biliapi.NewError(biliapi.KindNotFound, "未找到可下载的视频分P: %s", item.BVID)
	}
	multi := len(parts) > 1 || (item.CID > 0 && item.Page > 1)
	completed := state.completedFor(root, dir)
	folder := ""
	videoDir := dir
	if multi {
		folder = videoFolderName(title, item.BVID)
		videoDir = filepath.Join(dir, folder)
	}
	var files []string
	skipped := 0
	r.partTotal = len(parts)
	r.partIndex = 0
	defer func() {
		r.partTotal = 0
		r.partIndex = 0
	}()
	for _, part := range parts {
		r.partIndex++
		page := part.Page
		if page <= 0 {
			page = 1
		}
		key := downloadKey(item.BVID, page, multi)
		filename := multiPartFilename(part.Title, page, item.BVID)
		if !multi {
			filename = videoFilename(title, part.Title, page, false, item.BVID)
		}
		relPath := filename
		if folder != "" {
			relPath = filepath.Join(folder, filename)
		}
		if !opts.force {
			if existing := completed[key]; existing != "" {
				if fileExists(filepath.Join(dir, existing)) {
					skipped++
					continue
				}
				delete(completed, key)
			}
			if existing := findExistingVideo(dir, videoDir, item.BVID, page, multi); existing != "" {
				completed[key] = existing
				_ = state.save(root)
				skipped++
				r.a.logf("已存在，跳过: %s", existing)
				continue
			}
		}
		if err := r.downloadPart(ctx, item.BVID, part.Title, part.CID, page, multi, filename, videoDir); err != nil {
			return files, nil, skipped, err
		}
		completed[key] = relPath
		if err := state.save(root); err != nil {
			return files, nil, skipped, biliapi.NewError(biliapi.KindInternal, "保存下载状态失败: %v", err)
		}
		files = append(files, filepath.Join(videoDir, filename))
	}
	var covers []string
	if opts.cover {
		coverURL := item.Cover
		if coverURL == "" && item.Info != nil {
			coverURL = item.Info.Pic
		}
		if coverURL == "" {
			r.a.logf("封面地址缺失: %s", item.BVID)
		} else {
			coverName := coverFilename(title, item.BVID, coverURL)
			if multi {
				coverName = folderCoverFilename(coverURL)
			}
			key := item.BVID + "#cover"
			relCover := coverName
			if folder != "" {
				relCover = filepath.Join(folder, coverName)
			}
			coverPath := filepath.Join(dir, relCover)
			skipCover := false
			if !opts.force {
				if existing := completed[key]; existing != "" && fileExists(filepath.Join(dir, existing)) {
					skipCover = true
				}
				if !skipCover {
					if existing := findExistingCover(dir, item.BVID); existing != "" {
						completed[key] = existing
						_ = state.save(root)
						skipCover = true
					}
				}
			}
			if !skipCover {
				if err := os.MkdirAll(videoDir, 0o755); err != nil {
					return files, covers, skipped, biliapi.NewError(biliapi.KindInternal, "创建输出目录失败: %v", err)
				}
				referer := fmt.Sprintf("https://www.bilibili.com/video/%s/", item.BVID)
				if err := r.downloadFile(ctx, []string{coverURL}, coverPath, referer, "封面"); err != nil {
					return files, covers, skipped, err
				}
				completed[key] = relCover
				if err := state.save(root); err != nil {
					return files, covers, skipped, biliapi.NewError(biliapi.KindInternal, "保存下载状态失败: %v", err)
				}
				covers = append(covers, coverPath)
			}
		}
	}
	return files, covers, skipped, nil
}

func (r *downloadRunner) downloadPart(ctx context.Context, bvid, partTitle string, cid int64, page int, multi bool, filename, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return biliapi.NewError(biliapi.KindInternal, "创建输出目录失败: %v", err)
	}
	streams, err := r.c.PlayStreams(ctx, bvid, cid)
	if err != nil {
		return err
	}
	referer := fmt.Sprintf("https://www.bilibili.com/video/%s/", bvid)
	finalPath := filepath.Join(dir, filename)
	if streams.CombinedURL != "" {
		urls := append([]string{streams.CombinedURL}, streams.CombinedBackup...)
		if err := r.downloadFile(ctx, urls, finalPath, referer, "视频"); err != nil {
			return err
		}
		return nil
	}
	if streams.Video == nil {
		return biliapi.NewError(biliapi.KindUpstream, "视频 %s 缺少视频流（可能只有音频流）", bvid)
	}
	ffmpeg, err := r.ffmpegPath()
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(dir, ".bili-merge-")
	if err != nil {
		return biliapi.NewError(biliapi.KindInternal, "创建临时目录失败: %v", err)
	}
	defer os.RemoveAll(tmpDir)
	videoPath := filepath.Join(tmpDir, "video.m4s")
	if err := r.downloadFile(ctx, append([]string{streams.Video.URL}, streams.Video.BackupURLs...), videoPath, referer, "视频"); err != nil {
		return err
	}
	merged := filepath.Join(tmpDir, "merged.mp4")
	if streams.Audio != nil {
		audioPath := filepath.Join(tmpDir, "audio.m4s")
		if err := r.downloadFile(ctx, append([]string{streams.Audio.URL}, streams.Audio.BackupURLs...), audioPath, referer, "音频"); err != nil {
			return err
		}
		if err := mergeAV(ctx, ffmpeg, videoPath, audioPath, merged); err != nil {
			return err
		}
	} else {
		// Some very short clips (and silent uploads) have no DASH audio
		// stream at all. Remux the video-only stream instead of failing.
		r.a.logf("视频 %s 没有音频轨，仅封装视频流", bvid)
		if err := remuxVideo(ctx, ffmpeg, videoPath, merged); err != nil {
			return err
		}
	}
	if err := os.Rename(merged, finalPath); err != nil {
		return biliapi.NewError(biliapi.KindInternal, "保存视频失败: %v", err)
	}
	return nil
}

func (r *downloadRunner) downloadFile(ctx context.Context, urls []string, path, referer, label string) error {
	var lastErr error
	for _, u := range urls {
		if strings.TrimSpace(u) == "" {
			continue
		}
		for attempt := 0; attempt < 3; attempt++ {
			if err := r.downloadOnce(ctx, u, path, referer, label); err == nil {
				return nil
			} else {
				lastErr = err
				r.a.logf("下载失败（第 %d 次）: %v", attempt+1, err)
			}
			select {
			case <-ctx.Done():
				return biliapi.NewError(biliapi.KindNetwork, "下载已取消")
			case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
			}
		}
	}
	if lastErr == nil {
		lastErr = biliapi.NewError(biliapi.KindNetwork, "没有可用的下载地址")
	}
	return lastErr
}

func (r *downloadRunner) downloadOnce(ctx context.Context, url, path, referer, label string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return biliapi.NewError(biliapi.KindInvalidInput, "下载地址无效: %v", err)
	}
	req.Header.Set("User-Agent", r.c.UserAgent())
	req.Header.Set("Referer", referer)
	if ck := r.c.CookieHeader(); ck != "" {
		req.Header.Set("Cookie", ck)
	}
	resp, err := r.c.HTTPClientLong().Do(req)
	if err != nil {
		return biliapi.NewError(biliapi.KindNetwork, "下载请求失败: %v", err).Wrap(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return biliapi.NewError(biliapi.KindNetwork, "下载失败: HTTP %d", resp.StatusCode)
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return biliapi.NewError(biliapi.KindInternal, "创建文件失败: %v", err)
	}
	_, copyErr := r.copyWithRate(ctx, f, resp.Body, resp.ContentLength, label)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(tmp)
		return biliapi.NewError(biliapi.KindNetwork, "下载中断: %v", copyErr).Wrap(copyErr)
	}
	if closeErr != nil {
		os.Remove(tmp)
		return biliapi.NewError(biliapi.KindInternal, "写入文件失败: %v", closeErr)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return biliapi.NewError(biliapi.KindInternal, "保存文件失败: %v", err)
	}
	return nil
}

func (r *downloadRunner) copyWithRate(ctx context.Context, dst io.Writer, src io.Reader, total int64, label string) (int64, error) {
	interactive := isTTY(r.a.Err)
	prefix := r.progressPrefix()
	buf := make([]byte, 64*1024)
	var written int64
	start := time.Now()
	lastPrint := time.Time{}
	if !interactive {
		fmt.Fprintf(r.a.Err, "  %s下载%s...\n", prefix, label)
	}
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if _, err := dst.Write(buf[:n]); err != nil {
				return written, err
			}
			written += int64(n)
			if r.rate > 0 {
				expected := time.Duration(float64(written) / float64(r.rate) * float64(time.Second))
				if sleep := expected - time.Since(start); sleep > 0 {
					timer := time.NewTimer(sleep)
					select {
					case <-ctx.Done():
						timer.Stop()
						return written, ctx.Err()
					case <-timer.C:
					}
				}
			}
			if interactive && time.Since(lastPrint) > 200*time.Millisecond {
				lastPrint = time.Now()
				if total > 0 {
					fmt.Fprintf(r.a.Err, "\r  %s%s %5.1f%% (%s / %s)", prefix, label,
						float64(written)/float64(total)*100, humanSize(written), humanSize(total))
				} else {
					fmt.Fprintf(r.a.Err, "\r  %s%s %s", prefix, label, humanSize(written))
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, readErr
		}
	}
	if interactive {
		fmt.Fprintf(r.a.Err, "\r  %s%s 100%% (%s)%s\n", prefix, label, humanSize(written), strings.Repeat(" ", 12))
	} else {
		fmt.Fprintf(r.a.Err, "  %s完成%s: %s\n", prefix, label, humanSize(written))
	}
	return written, nil
}

func (r *downloadRunner) ffmpegPath() (string, error) {
	if r.ffmpegChecked {
		if r.ffmpeg == "" {
			return "", biliapi.NewError(biliapi.KindInternal, "未检测到 ffmpeg。下载 DASH 视频需要 ffmpeg 合并音视频，请安装后加入 PATH")
		}
		return r.ffmpeg, nil
	}
	r.ffmpegChecked = true
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", biliapi.NewError(biliapi.KindInternal, "未检测到 ffmpeg。下载 DASH 视频需要 ffmpeg 合并音视频，请安装后加入 PATH")
	}
	r.ffmpeg = path
	r.a.logf("使用 ffmpeg: %s", path)
	return path, nil
}

func mergeAV(ctx context.Context, ffmpeg, video, audio, out string) error {
	return ffmpegCopy(ctx, ffmpeg, out, video, audio)
}

func remuxVideo(ctx context.Context, ffmpeg, video, out string) error {
	return ffmpegCopy(ctx, ffmpeg, out, video)
}

func ffmpegCopy(ctx context.Context, ffmpeg, out string, inputs ...string) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	for _, in := range inputs {
		args = append(args, "-i", in)
	}
	args = append(args, "-c", "copy", "-movflags", "+faststart", out)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return biliapi.NewError(biliapi.KindInternal, "ffmpeg 处理失败: %v (%s)", err, msg)
	}
	return nil
}

func parseRateLimit(raw string) (int64, error) {
	original := strings.TrimSpace(raw)
	raw = strings.ToLower(original)
	raw = strings.TrimSpace(strings.TrimSuffix(raw, "/s"))
	if raw == "" || raw == "0" || raw == "none" || raw == "unlimited" {
		return 0, nil
	}
	if strings.HasSuffix(raw, "b") {
		raw = strings.TrimSpace(strings.TrimSuffix(raw, "b"))
	}
	mult := float64(1)
	switch raw[len(raw)-1] {
	case 'k':
		mult = 1024
		raw = raw[:len(raw)-1]
	case 'm':
		mult = 1024 * 1024
		raw = raw[:len(raw)-1]
	case 'g':
		mult = 1024 * 1024 * 1024
		raw = raw[:len(raw)-1]
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || value < 0 {
		return 0, biliapi.NewError(biliapi.KindInvalidInput, "无效的限速值: %s", original)
	}
	rate := int64(value * mult)
	if rate == 0 {
		return 0, nil
	}
	return rate, nil
}

func downloadKey(bvid string, page int, multi bool) string {
	_ = multi
	if page > 1 {
		return bvid + "#" + strconv.Itoa(page)
	}
	return bvid
}

func findExistingVideo(root, videoDir, bvid string, page int, multi bool) string {
	dirs := []string{videoDir}
	if filepath.Clean(videoDir) != filepath.Clean(root) {
		// Old versions put multi-P parts next to single-P videos.
		dirs = append(dirs, root)
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".mp4") {
				continue
			}
			if !partFilenameMatches(e.Name(), bvid, page, multi) {
				continue
			}
			rel, err := filepath.Rel(root, filepath.Join(dir, e.Name()))
			if err != nil {
				return e.Name()
			}
			return rel
		}
	}
	return ""
}

func partFilenameMatches(name, bvid string, page int, multi bool) bool {
	if !strings.Contains(name, "["+bvid+"]") {
		return false
	}
	if !multi {
		return true
	}
	if page > 1 {
		return strings.HasPrefix(name, fmt.Sprintf("P%d ", page)) ||
			strings.Contains(name, fmt.Sprintf(" - P%d ", page))
	}
	return strings.HasPrefix(name, "P1 ") || !strings.Contains(name, " - P")
}

func coverExt(coverURL string) string {
	path := coverURL
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
	default:
		ext = ".jpg"
	}
	return ext
}

func coverFilename(title, bvid, coverURL string) string {
	if strings.TrimSpace(title) == "" {
		title = "video"
	}
	return fmt.Sprintf("%s [%s].cover%s", sanitizeFilename(title), bvid, coverExt(coverURL))
}

func folderCoverFilename(coverURL string) string {
	return "cover" + coverExt(coverURL)
}

func findExistingCover(dir, bvid string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.Contains(e.Name(), "["+bvid+"].cover") {
			return e.Name()
		}
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.Contains(e.Name(), "["+bvid+"]") {
			continue
		}
		subEntries, err := os.ReadDir(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		for _, sub := range subEntries {
			if sub.IsDir() {
				continue
			}
			if strings.HasPrefix(strings.ToLower(sub.Name()), "cover.") {
				return filepath.Join(e.Name(), sub.Name())
			}
		}
	}
	return ""
}

func videoFolderName(title, bvid string) string {
	if strings.TrimSpace(title) == "" {
		title = "video"
	}
	return fmt.Sprintf("%s [%s]", sanitizeFilename(title), bvid)
}

func multiPartFilename(partTitle string, page int, bvid string) string {
	if page <= 0 {
		page = 1
	}
	part := ""
	if strings.TrimSpace(partTitle) != "" {
		part = sanitizeFilename(partTitle)
	}
	if part == "" {
		return fmt.Sprintf("P%d [%s].mp4", page, bvid)
	}
	return fmt.Sprintf("P%d %s [%s].mp4", page, part, bvid)
}

func videoFilename(title, partTitle string, page int, multi bool, bvid string) string {
	if strings.TrimSpace(title) == "" {
		title = "video"
	}
	name := sanitizeFilename(title)
	if multi && page > 1 {
		part := sanitizeFilename(partTitle)
		if part == "" {
			part = fmt.Sprintf("P%d", page)
		}
		return fmt.Sprintf("%s - P%d %s [%s].mp4", name, page, part, bvid)
	}
	return fmt.Sprintf("%s [%s].mp4", name, bvid)
}

func downloadSourceDir(root, category, name string, id int64) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "untitled"
	}
	component := fmt.Sprintf("%s (%d)", sanitizeFilename(name), id)
	if category == "" {
		return filepath.Join(root, component)
	}
	return filepath.Join(root, category, component)
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Size() > 0
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
