package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func newToolCommands(a *App) []*cobra.Command {
	return []*cobra.Command{newAudioCommand(a), newDownloadCommand(a)}
}

func newAudioCommand(a *App) *cobra.Command {
	var (
		segment int
		noSplit bool
		output  string
	)
	cmd := &cobra.Command{
		Use:   "audio <BV号或URL>",
		Short: "下载视频音频并切分为 ASR 可用的 WAV 片段",
		Long: `下载视频音频。默认切分为 16kHz 单声道 PCM WAV（需要 ffmpeg），
也可以使用 --no-split 直接保存完整 m4a 文件。`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !noSplit && (segment < 5 || segment > 300) {
				return biliapi.NewError(biliapi.KindInvalidInput, "--segment 取值范围为 5-300 秒")
			}
			ctx := cmd.Context()
			cred, err := a.credential(modeRead)
			if err != nil {
				return err
			}
			c := a.client(cred)
			bvid, err := c.ResolveVideo(ctx, args[0])
			if err != nil {
				return err
			}
			info, err := c.VideoInfo(ctx, bvid)
			if err != nil {
				return err
			}
			title := info.Title
			safeTitle := sanitizeFilename(title)
			play, err := c.PlayURL(ctx, bvid, info.CID)
			if err != nil {
				return err
			}

			outDir := output
			if outDir != "" {
				outDir = expandHome(outDir)
			} else {
				outDir = filepath.Join(os.TempDir(), "bili-cli", safeTitle)
			}
			fmt.Fprintf(a.Err, "🎵 %s (%s)\n", title, formatDuration(info.Duration))

			if noSplit {
				path := filepath.Join(outDir, safeTitle+".m4a")
				fmt.Fprintf(a.Err, "下载音频到 %s ...\n", path)
				n, err := downloadAudio(ctx, a, c, play, path)
				if err != nil {
					return err
				}
				if a.Format != "" {
					_, err = a.emit(map[string]any{
						"title": title,
						"bvid":  bvid,
						"file":  path,
						"bytes": n,
					})
					return err
				}
				fmt.Fprintf(a.Out, "✅ 音频已保存: %s (%s)\n", path, humanSize(n))
				return nil
			}

			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return biliapi.NewError(biliapi.KindInternal, "创建输出目录失败: %v", err).Wrap(err)
			}
			rawPath := filepath.Join(outDir, "_raw.m4s")
			fmt.Fprintf(a.Err, "下载音频到临时文件 ...\n")
			n, err := downloadAudio(ctx, a, c, play, rawPath)
			if err != nil {
				return err
			}
			fmt.Fprintf(a.Err, "下载完成 (%s)，使用 ffmpeg 切分...\n", humanSize(n))
			_ = removeSegments(outDir)
			files, err := splitWithFFmpeg(ctx, rawPath, outDir, segment)
			if err != nil {
				return err
			}
			_ = os.Remove(rawPath)
			var total int64
			for _, f := range files {
				if st, err := os.Stat(f); err == nil {
					total += st.Size()
				}
			}
			if a.Format != "" {
				_, err = a.emit(map[string]any{
					"title":      title,
					"bvid":       bvid,
					"output_dir": outDir,
					"segment":    segment,
					"segments":   len(files),
					"files":      files,
					"bytes":      total,
				})
				return err
			}
			fmt.Fprintf(a.Out, "✅ 切分完成: %d 段 (每段 ~%ds)\n", len(files), segment)
			fmt.Fprintf(a.Out, "   输出目录: %s\n", outDir)
			for _, f := range files {
				size := int64(0)
				if st, err := os.Stat(f); err == nil {
					size = st.Size()
				}
				fmt.Fprintf(a.Out, "   %s  (%s)\n", filepath.Base(f), humanSize(size))
			}
			return nil
		},
	}
	cmd.Flags().IntVarP(&segment, "segment", "s", 25, "每段时长（秒，5-300）")
	cmd.Flags().BoolVar(&noSplit, "no-split", false, "不切分，保存完整 m4a")
	cmd.Flags().StringVarP(&output, "output", "o", "", "输出目录（默认系统临时目录）")
	return cmd
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[1:])
		}
	}
	return path
}

func downloadAudio(ctx context.Context, a *App, c *biliapi.Client, play *biliapi.PlayURL, path string) (int64, error) {
	urls := append([]string{play.URL}, play.BackupURLs...)
	var lastErr error
	for _, u := range urls {
		if u == "" {
			continue
		}
		n, err := downloadOnce(ctx, a, c, u, path)
		if err == nil {
			return n, nil
		}
		lastErr = err
		a.logf("下载失败，尝试备用地址: %v", err)
	}
	if lastErr == nil {
		lastErr = biliapi.NewError(biliapi.KindNetwork, "没有可用的音频地址")
	}
	return 0, lastErr
}

func downloadOnce(ctx context.Context, a *App, c *biliapi.Client, url, path string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, biliapi.NewError(biliapi.KindInternal, "创建输出目录失败: %v", err).Wrap(err)
	}
	tmp := path + ".part"
	hc := c.HTTPClientLong()
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return 0, biliapi.NewError(biliapi.KindNetwork, "已取消")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return 0, biliapi.NewError(biliapi.KindInvalidInput, "音频地址无效: %v", err)
		}
		req.Header.Set("User-Agent", c.UserAgent())
		req.Header.Set("Referer", "https://www.bilibili.com/")
		if ck := c.CookieHeader(); ck != "" {
			req.Header.Set("Cookie", ck)
		}
		resp, err := hc.Do(req)
		if err != nil {
			lastErr = biliapi.NewError(biliapi.KindNetwork, "下载音频失败: %v", err).Wrap(err)
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			lastErr = biliapi.NewError(biliapi.KindNetwork, "下载音频失败: HTTP %d", resp.StatusCode)
			if resp.StatusCode >= 500 {
				time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
				continue
			}
			return 0, lastErr
		}
		f, err := os.Create(tmp)
		if err != nil {
			resp.Body.Close()
			return 0, biliapi.NewError(biliapi.KindInternal, "创建音频文件失败: %v", err).Wrap(err)
		}
		written, copyErr := copyWithProgress(ctx, a, f, resp.Body, resp.ContentLength)
		closeErr := f.Close()
		resp.Body.Close()
		if copyErr != nil {
			os.Remove(tmp)
			lastErr = biliapi.NewError(biliapi.KindNetwork, "下载音频中断: %v", copyErr).Wrap(copyErr)
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
			continue
		}
		if closeErr != nil {
			os.Remove(tmp)
			return 0, biliapi.NewError(biliapi.KindInternal, "写入音频失败: %v", closeErr).Wrap(closeErr)
		}
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(tmp)
			return 0, biliapi.NewError(biliapi.KindInternal, "保存音频失败: %v", err).Wrap(err)
		}
		return written, nil
	}
	os.Remove(tmp)
	if lastErr == nil {
		lastErr = biliapi.NewError(biliapi.KindNetwork, "下载音频失败")
	}
	return 0, lastErr
}

// copyWithProgress copies the stream and, on a TTY, prints a single-line
// percentage. Non-TTY runs stay quiet so pipes and agents get clean output.
func copyWithProgress(ctx context.Context, a *App, dst io.Writer, src io.Reader, total int64) (int64, error) {
	interactive := isTTY(a.Err) && total > 0
	buf := make([]byte, 256*1024)
	var written int64
	lastPrint := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return written, werr
			}
			written += int64(n)
			if interactive && time.Since(lastPrint) > 200*time.Millisecond {
				lastPrint = time.Now()
				pct := float64(written) / float64(total) * 100
				fmt.Fprintf(a.Err, "\r下载中... %5.1f%% (%s / %s)", pct, humanSize(written), humanSize(total))
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return written, rerr
		}
	}
	if interactive {
		fmt.Fprintf(a.Err, "\r下载完成: %s%s\n", humanSize(written), strings.Repeat(" ", 24))
	}
	return written, nil
}

func splitWithFFmpeg(ctx context.Context, rawPath, outDir string, segment int) ([]string, error) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, biliapi.NewError(biliapi.KindInternal,
			"音频切分需要 ffmpeg，请先安装并确保在 PATH 中；或使用 --no-split 直接保存完整音频")
	}
	pattern := filepath.Join(outDir, "seg_%03d.wav")
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", rawPath,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
		"-f", "segment", "-segment_format", "wav", "-segment_time", strconv.Itoa(segment),
		pattern,
	}
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, biliapi.NewError(biliapi.KindNetwork, "已取消")
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, biliapi.NewError(biliapi.KindInternal, "ffmpeg 切分失败: %v (%s)", err, msg)
	}
	files, _ := filepath.Glob(filepath.Join(outDir, "seg_*.wav"))
	sort.Strings(files)
	if len(files) == 0 {
		return nil, biliapi.NewError(biliapi.KindInternal, "ffmpeg 未生成任何片段")
	}
	return files, nil
}

// removeSegments clears stale seg_NNN.wav files from earlier runs.
func removeSegments(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "seg_[0-9][0-9][0-9].wav"))
	if err != nil {
		return err
	}
	for _, f := range files {
		_ = os.Remove(f)
	}
	return nil
}
