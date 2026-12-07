package biliapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// CreatorUploadOptions describes a single-file video upload.
type CreatorUploadOptions struct {
	FilePath      string
	Title         string
	Desc          string
	Tag           string
	TID           int64
	Copyright     int
	NoReprint     int
	IsOnlySelf    int
	NoDisturbance int
	Dynamic       string
	// OnProgress is called after each uploaded chunk.
	OnProgress func(stage string, current, total int64)
}

// CreatorUploadResult is returned after a successful submission.
type CreatorUploadResult struct {
	AID      int64
	BVID     string
	Filename string
}

type preuploadResponse struct {
	OK        flexInt64 `json:"OK"`
	Auth      string    `json:"auth"`
	BizID     flexInt64 `json:"biz_id"`
	ChunkSize flexInt64 `json:"chunk_size"`
	Endpoint  string    `json:"endpoint"`
	Endpoints []string  `json:"endpoints"`
	UposURI   string    `json:"upos_uri"`
	PutQuery  string    `json:"put_query"`
	Threads   flexInt64 `json:"threads"`
	Timeout   flexInt64 `json:"timeout"`
}

type uposMetaResponse struct {
	OK       flexInt64 `json:"OK"`
	Bucket   string    `json:"bucket"`
	Key      string    `json:"key"`
	UploadID string    `json:"upload_id"`
}

// UploadCreatorVideo uploads a local file and submits it to the creator center.
func (c *Client) UploadCreatorVideo(ctx context.Context, opts CreatorUploadOptions) (*CreatorUploadResult, error) {
	title := strings.TrimSpace(opts.Title)
	desc := strings.TrimSpace(opts.Desc)
	tag := strings.TrimSpace(opts.Tag)
	if title == "" {
		return nil, NewError(KindInvalidInput, "视频标题不能为空")
	}
	if utf8.RuneCountInString(title) > 80 {
		return nil, NewError(KindInvalidInput, "视频标题不能超过 80 字")
	}
	if utf8.RuneCountInString(desc) > 2000 {
		return nil, NewError(KindInvalidInput, "简介不能超过 2000 字")
	}
	tags := splitTags(tag)
	if len(tags) == 0 {
		return nil, NewError(KindInvalidInput, "至少需要一个视频标签")
	}
	if len(tags) > 10 {
		return nil, NewError(KindInvalidInput, "标签最多 10 个")
	}
	if opts.TID <= 0 {
		opts.TID = 21
	}
	if opts.Copyright != 2 {
		opts.Copyright = 1
	}
	if opts.NoReprint != 0 {
		opts.NoReprint = 1
	}
	if opts.IsOnlySelf != 0 {
		opts.IsOnlySelf = 1
	}
	st, err := os.Stat(opts.FilePath)
	if err != nil {
		return nil, NewError(KindInvalidInput, "无法读取视频文件: %v", err)
	}
	if st.IsDir() || st.Size() <= 0 {
		return nil, NewError(KindInvalidInput, "不是有效的视频文件: %s", opts.FilePath)
	}
	fileSize := st.Size()

	csrf, err := c.csrf()
	if err != nil {
		return nil, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress("preupload", 0, fileSize)
	}
	pre, err := c.preupload(ctx, filepath.Base(opts.FilePath), fileSize)
	if err != nil {
		return nil, err
	}
	chunkSize := pre.ChunkSize.Int64()
	if chunkSize <= 0 {
		chunkSize = 10 * 1024 * 1024
	}
	uploadURL, err := uposURL(pre)
	if err != nil {
		return nil, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress("meta", 0, fileSize)
	}
	meta, err := c.uposInit(ctx, pre, uploadURL, fileSize, chunkSize)
	if err != nil {
		return nil, err
	}

	chunks := (fileSize + chunkSize - 1) / chunkSize
	if err := c.uposUploadParts(ctx, opts, pre, uploadURL, meta.UploadID, chunkSize, chunks, fileSize); err != nil {
		return nil, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress("finish", fileSize, fileSize)
	}
	if err := c.uposFinish(ctx, pre, uploadURL, meta.UploadID, chunks, filepath.Base(opts.FilePath)); err != nil {
		return nil, err
	}

	if opts.OnProgress != nil {
		opts.OnProgress("submit", fileSize, fileSize)
	}
	filename := strings.TrimSuffix(filepath.Base(pre.UposURI), filepath.Ext(pre.UposURI))
	payload := map[string]any{
		"videos": []map[string]any{{
			"filename": filename,
			"title":    title,
			"desc":     "",
			"cid":      pre.BizID.Int64(),
		}},
		"cover":              "",
		"cover43":            "",
		"title":              title,
		"copyright":          opts.Copyright,
		"tid":                opts.TID,
		"tag":                strings.Join(tags, ","),
		"desc_format_id":     9999,
		"desc":               desc,
		"recreate":           -1,
		"dynamic":            opts.Dynamic,
		"interactive":        0,
		"act_reserve_create": 0,
		"no_disturbance":     opts.NoDisturbance,
		"no_reprint":         opts.NoReprint,
		"subtitle":           map[string]any{"open": 0, "lan": ""},
		"dolby":              0,
		"lossless_music":     0,
		"up_selection_reply": false,
		"up_close_reply":     false,
		"up_close_danmu":     false,
		"web_os":             3,
		"is_only_self":       opts.IsOnlySelf,
		"csrf":               csrf,
	}
	url := c.memberURL + "/x/vu/web/add/v3?ts=" + strconv.FormatInt(time.Now().UnixMilli(), 10) +
		"&csrf=" + EncodeURIComponent(csrf)
	data, err := c.PostJSONURL(ctx, url, payload, requestMeta{
		Referer: "https://member.bilibili.com/",
		Origin:  "https://member.bilibili.com",
	})
	if err != nil {
		return nil, err
	}
	var result struct {
		AID  flexInt64 `json:"aid"`
		BVID string    `json:"bvid"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, NewError(KindUpstream, "解析投稿结果失败: %v", err).Wrap(err)
	}
	if opts.OnProgress != nil {
		opts.OnProgress("done", fileSize, fileSize)
	}
	return &CreatorUploadResult{AID: result.AID.Int64(), BVID: result.BVID, Filename: filename}, nil
}

func (c *Client) preupload(ctx context.Context, name string, size int64) (*preuploadResponse, error) {
	params := map[string]string{
		"name":          name,
		"size":          strconv.FormatInt(size, 10),
		"r":             "upos",
		"profile":       "ugcfx/bup",
		"ssl":           "0",
		"version":       "2.14.0.0",
		"build":         "2140000",
		"probe_version": "20221109",
	}
	url := c.memberURL + "/preupload?" + EncodeQuery(params)
	body, _, err := c.getRawURL(ctx, url, requestMeta{Referer: "https://member.bilibili.com/"})
	if err != nil {
		return nil, err
	}
	var pre preuploadResponse
	if err := json.Unmarshal(body, &pre); err != nil {
		return nil, NewError(KindUpstream, "解析预上传响应失败: %v", err).Wrap(err)
	}
	if pre.OK.Int64() != 1 || pre.Auth == "" || pre.UposURI == "" || pre.Endpoint == "" {
		return nil, NewError(KindUpstream, "预上传失败: %s", snippet(body))
	}
	return &pre, nil
}

func uposURL(pre *preuploadResponse) (string, error) {
	endpoint := strings.TrimSpace(pre.Endpoint)
	if strings.HasPrefix(endpoint, "//") {
		endpoint = "https:" + endpoint
	} else if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://" + endpoint
	}
	path := strings.TrimPrefix(pre.UposURI, "upos://")
	path = strings.TrimPrefix(path, "/")
	if path == "" {
		return "", NewError(KindUpstream, "预上传未返回有效的 upos_uri")
	}
	return strings.TrimRight(endpoint, "/") + "/" + path, nil
}

func (c *Client) uposInit(ctx context.Context, pre *preuploadResponse, uploadURL string, size, chunkSize int64) (*uposMetaResponse, error) {
	q := EncodeQuery(map[string]string{
		"uploads":  "",
		"output":   "json",
		"profile":  "ugcfx/bup",
		"filesize": strconv.FormatInt(size, 10),
		"partsize": strconv.FormatInt(chunkSize, 10),
		"biz_id":   strconv.FormatInt(pre.BizID.Int64(), 10),
	})
	status, body, err := c.uposRequest(ctx, http.MethodPost, uploadURL+"?"+q, map[string]string{
		"X-Upos-Auth": pre.Auth,
	}, nil, 0)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, NewError(KindUpstream, "初始化上传失败 (HTTP %d): %s", status, snippet(body))
	}
	var meta uposMetaResponse
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, NewError(KindUpstream, "解析上传初始化响应失败: %v", err).Wrap(err)
	}
	if meta.UploadID == "" {
		return nil, NewError(KindUpstream, "上传初始化未返回 upload_id: %s", snippet(body))
	}
	return &meta, nil
}

func (c *Client) uposUploadParts(ctx context.Context, opts CreatorUploadOptions, pre *preuploadResponse, uploadURL, uploadID string, chunkSize, chunks, total int64) error {
	f, err := os.Open(opts.FilePath)
	if err != nil {
		return NewError(KindInvalidInput, "打开视频文件失败: %v", err)
	}
	defer f.Close()
	for i := int64(0); i < chunks; i++ {
		start := i * chunkSize
		n := chunkSize
		if start+n > total {
			n = total - start
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(io.NewSectionReader(f, start, n), data); err != nil {
			return NewError(KindInternal, "读取视频分块失败: %v", err).Wrap(err)
		}
		q := EncodeQuery(map[string]string{
			"partNumber": strconv.FormatInt(i+1, 10),
			"uploadId":   uploadID,
			"chunk":      strconv.FormatInt(i, 10),
			"chunks":     strconv.FormatInt(chunks, 10),
			"size":       strconv.FormatInt(n, 10),
			"start":      strconv.FormatInt(start, 10),
			"end":        strconv.FormatInt(start+n, 10),
			"total":      strconv.FormatInt(total, 10),
		})
		var lastErr error
		ok := false
		for attempt := 0; attempt < 3; attempt++ {
			status, body, err := c.uposRequest(ctx, http.MethodPut, uploadURL+"?"+q, map[string]string{
				"X-Upos-Auth":  pre.Auth,
				"Content-Type": "application/octet-stream",
			}, bytes.NewReader(data), n)
			if err != nil {
				lastErr = err
			} else if status >= 200 && status < 300 {
				ok = true
				_ = body
				break
			} else {
				lastErr = NewError(KindUpstream, "上传分块 %d 失败 (HTTP %d): %s", i+1, status, snippet(body))
			}
			select {
			case <-ctx.Done():
				return NewError(KindNetwork, "上传已取消")
			case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
			}
		}
		if !ok {
			if lastErr == nil {
				lastErr = NewError(KindUpstream, "上传分块 %d 失败", i+1)
			}
			return lastErr
		}
		if opts.OnProgress != nil {
			opts.OnProgress("upload", start+n, total)
		}
	}
	return nil
}

func (c *Client) uposFinish(ctx context.Context, pre *preuploadResponse, uploadURL, uploadID string, chunks int64, name string) error {
	parts := make([]map[string]any, 0, chunks)
	for i := int64(1); i <= chunks; i++ {
		parts = append(parts, map[string]any{"partNumber": i, "eTag": "etag"})
	}
	body, err := json.Marshal(map[string]any{"parts": parts})
	if err != nil {
		return NewError(KindInternal, "序列化分块信息失败: %v", err)
	}
	q := EncodeQuery(map[string]string{
		"output":   "json",
		"name":     name,
		"profile":  "ugcfx/bup",
		"uploadId": uploadID,
		"biz_id":   strconv.FormatInt(pre.BizID.Int64(), 10),
	})
	status, resp, err := c.uposRequest(ctx, http.MethodPost, uploadURL+"?"+q, map[string]string{
		"X-Upos-Auth":  pre.Auth,
		"Content-Type": "application/json; charset=UTF-8",
	}, bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return NewError(KindUpstream, "结束上传失败 (HTTP %d): %s", status, snippet(resp))
	}
	var meta uposMetaResponse
	if json.Unmarshal(resp, &meta) == nil && meta.OK.Int64() != 1 && meta.Key == "" {
		return NewError(KindUpstream, "结束上传失败: %s", snippet(resp))
	}
	return nil
}

func (c *Client) uposRequest(ctx context.Context, method, url string, headers map[string]string, body io.Reader, contentLength int64) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, nil, NewError(KindInternal, "构造上传请求失败: %v", err).Wrap(err)
	}
	req.Header.Set("User-Agent", c.ua)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if body != nil && contentLength > 0 {
		req.ContentLength = contentLength
	}
	resp, err := c.HTTPClientLong().Do(req)
	if err != nil {
		return 0, nil, NewError(KindNetwork, "上传请求失败: %v", err).Wrap(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return 0, nil, NewError(KindNetwork, "读取上传响应失败: %v", err).Wrap(err)
	}
	return resp.StatusCode, data, nil
}

func splitTags(raw string) []string {
	raw = strings.ReplaceAll(raw, "，", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
