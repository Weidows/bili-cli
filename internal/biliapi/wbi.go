package biliapi

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// mixinKeyEncTab is the WBI key permutation table. It is stable and public.
var mixinKeyEncTab = []int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35, 27, 43, 5, 49,
	33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13, 37, 48, 7, 16, 24, 55, 40,
	61, 26, 17, 0, 1, 60, 51, 30, 4, 22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11,
	36, 20, 34, 44, 52,
}

// MixinKey derives the 32-byte WBI signing key from img_key and sub_key.
func MixinKey(imgKey, subKey string) string {
	raw := imgKey + subKey
	if len(raw) < 64 {
		return ""
	}
	var b strings.Builder
	b.Grow(32)
	for _, idx := range mixinKeyEncTab {
		if idx < 0 || idx >= len(raw) {
			return ""
		}
		b.WriteByte(raw[idx])
	}
	key := b.String()
	if len(key) > 32 {
		key = key[:32]
	}
	return key
}

// EncodeURIComponent mirrors JavaScript's encodeURIComponent: spaces become
// %20 (not '+') and percent escapes use uppercase hex, as WBI requires.
func EncodeURIComponent(s string) string {
	const upperhex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s) * 3)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isUnreserved(c) {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperhex[c>>4])
		b.WriteByte(upperhex[c&0x0f])
	}
	return b.String()
}

func isUnreserved(c byte) bool {
	switch {
	case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9':
		return true
	case c == '-', c == '_', c == '.', c == '~', c == '!', c == '*', c == '\'', c == '(', c == ')':
		return true
	}
	return false
}

// EncodeQuery encodes params in sorted-key order using EncodeURIComponent.
func EncodeQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(EncodeURIComponent(k))
		b.WriteByte('=')
		b.WriteString(EncodeURIComponent(params[k]))
	}
	return b.String()
}

// SignParams adds wts and w_rid to a copy of params and returns the signed
// query string. Values containing !'()* are filtered, matching web behavior.
func SignParams(params map[string]string, imgKey, subKey string, timestamp int64) (string, error) {
	mixin := MixinKey(imgKey, subKey)
	if mixin == "" {
		return "", NewError(KindUpstream, "WBI 密钥无效（img_key/sub_key 为空）")
	}
	signed := make(map[string]string, len(params)+2)
	for k, v := range params {
		signed[k] = filterWBIValue(v)
	}
	signed["wts"] = strconv.FormatInt(timestamp, 10)

	query := EncodeQuery(signed)
	sum := md5.Sum([]byte(query + mixin))
	signed["w_rid"] = hex.EncodeToString(sum[:])

	return EncodeQuery(signed), nil
}

func filterWBIValue(v string) string {
	if !strings.ContainsAny(v, "!'()*") {
		return v
	}
	return strings.Map(func(r rune) rune {
		switch r {
		case '!', '\'', '(', ')', '*':
			return -1
		}
		return r
	}, v)
}

// SignParamsMap is a convenience wrapper returning a new parameter map,
// useful for tests and callers that need the individual fields.
func SignParamsMap(params map[string]string, imgKey, subKey string, timestamp int64) (map[string]string, error) {
	query, err := SignParams(params, imgKey, subKey, timestamp)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	for _, pair := range strings.Split(query, "&") {
		k, v, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		decoded, err := decodeComponent(v)
		if err != nil {
			return nil, err
		}
		out[decodeMust(k)] = decoded
	}
	return out, nil
}

func decodeComponent(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		if i+2 >= len(s) {
			return "", fmt.Errorf("非法百分号编码: %s", s)
		}
		hi, ok1 := hexVal(s[i+1])
		lo, ok2 := hexVal(s[i+2])
		if !ok1 || !ok2 {
			return "", fmt.Errorf("非法百分号编码: %s", s)
		}
		b.WriteByte(hi<<4 | lo)
		i += 2
	}
	return b.String(), nil
}

func decodeMust(s string) string {
	v, err := decodeComponent(s)
	if err != nil {
		return s
	}
	return v
}

func hexVal(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10, true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}
