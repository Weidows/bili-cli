package biliapi

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Danmaku fetches the real-time danmaku pool for a video part. It prefers the
// XML endpoint and falls back to comment.bilibili.com. The payload is normally
// deflate-compressed, so both zlib and raw-deflate are handled.
func (c *Client) Danmaku(ctx context.Context, cid int64) ([]Danmaku, error) {
	if cid <= 0 {
		return nil, NewError(KindInvalidInput, "无效的 cid: %d", cid)
	}
	urls := []string{
		fmt.Sprintf("%s/x/v1/dm/list.so?oid=%d", c.baseURL, cid),
		fmt.Sprintf("%s/%d.xml", c.commentURL, cid),
	}
	var lastErr error
	for _, u := range urls {
		body, encoding, err := c.getRawURL(ctx, u, requestMeta{Referer: webReferer})
		if err != nil {
			lastErr = err
			c.logf("弹幕接口失败，尝试下一个地址: %v", err)
			continue
		}
		decoded, err := decodeMaybeCompressed(body, encoding)
		if err != nil {
			lastErr = err
			continue
		}
		decoded = bytes.TrimSpace(bytes.TrimPrefix(decoded, []byte{0xEF, 0xBB, 0xBF}))
		if len(decoded) == 0 || decoded[0] != '<' {
			lastErr = NewError(KindUpstream, "弹幕接口返回了非 XML 数据")
			continue
		}
		var doc danmakuDoc
		if err := xml.Unmarshal(decoded, &doc); err != nil {
			lastErr = NewError(KindUpstream, "解析弹幕 XML 失败: %v", err).Wrap(err)
			continue
		}
		items := make([]Danmaku, 0, len(doc.D))
		for _, d := range doc.D {
			if item, ok := parseDanmaku(d.P, d.Text); ok {
				items = append(items, item)
			}
		}
		sort.SliceStable(items, func(i, j int) bool { return items[i].Time < items[j].Time })
		return items, nil
	}
	if lastErr == nil {
		lastErr = NewError(KindUpstream, "获取弹幕失败")
	}
	return nil, lastErr
}

type danmakuDoc struct {
	XMLName xml.Name `xml:"i"`
	D       []struct {
		P    string `xml:"p,attr"`
		Text string `xml:",chardata"`
	} `xml:"d"`
}

func parseDanmaku(p, text string) (Danmaku, bool) {
	parts := strings.Split(p, ",")
	if len(parts) < 8 {
		return Danmaku{}, false
	}
	atof := func(s string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v
	}
	atoi := func(s string) int {
		v, _ := strconv.Atoi(strings.TrimSpace(s))
		return v
	}
	atol := func(s string) int64 {
		v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v
	}
	return Danmaku{
		Time:       atof(parts[0]),
		Mode:       atoi(parts[1]),
		FontSize:   atoi(parts[2]),
		Color:      atol(parts[3]),
		CTime:      atol(parts[4]),
		Pool:       atoi(parts[5]),
		AuthorHash: strings.TrimSpace(parts[6]),
		ID:         strings.TrimSpace(parts[7]),
		Text:       strings.TrimSpace(text),
	}, true
}

func decodeMaybeCompressed(body []byte, encoding string) ([]byte, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] == '<' {
		return body, nil
	}
	enc := strings.ToLower(encoding)
	if strings.Contains(enc, "gzip") {
		if out, err := gunzip(body); err == nil {
			return out, nil
		}
	}
	if strings.Contains(enc, "deflate") {
		if out, err := zlibInflate(body); err == nil {
			return out, nil
		}
		if out, err := flateInflate(body); err == nil {
			return out, nil
		}
	}
	// Header may be missing or wrong; try the common formats.
	if out, err := zlibInflate(body); err == nil {
		return out, nil
	}
	if out, err := flateInflate(body); err == nil {
		return out, nil
	}
	if out, err := gunzip(body); err == nil {
		return out, nil
	}
	return body, nil
}

func zlibInflate(data []byte) ([]byte, error) {
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 32<<20))
}

func flateInflate(data []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 32<<20))
}

func gunzip(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 32<<20))
}
