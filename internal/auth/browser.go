package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// BrowserImport is the result of scanning local browsers for Bilibili cookies.
type BrowserImport struct {
	Browser  string
	Profile  string
	Cookies  map[string]string
	Warnings []string
}

type chromiumSpec struct {
	Name       string
	DataDir    string
	KeyService string // macOS Keychain service / Linux Secret Service hint
}

// ImportFromBrowsers scans Chrome/Edge/Brave/Chromium and Firefox for a
// logged-in bilibili.com session. It is best effort: unavailable or
// undecryptable profiles produce warnings instead of hard failures.
func ImportFromBrowsers() *BrowserImport {
	res := &BrowserImport{Cookies: map[string]string{}}
	specs := chromiumSpecs()
	for _, spec := range specs {
		if spec.DataDir == "" {
			continue
		}
		if _, err := os.Stat(spec.DataDir); err != nil {
			continue
		}
		for _, profile := range chromiumProfiles(spec.DataDir) {
			cookies, err := readChromiumCookies(spec, profile)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s/%s: %v", spec.Name, profile.Name, err))
				continue
			}
			if mergeCookies(res.Cookies, cookies) {
				res.Browser = spec.Name
				res.Profile = profile.Name
				return res
			}
		}
	}
	for _, root := range firefoxRoots() {
		if root == "" {
			continue
		}
		for _, profile := range firefoxProfiles(root) {
			cookies, err := readFirefoxCookies(profile)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("Firefox/%s: %v", filepath.Base(profile), err))
				continue
			}
			if mergeCookies(res.Cookies, cookies) {
				res.Browser = "Firefox"
				res.Profile = filepath.Base(profile)
				return res
			}
		}
	}
	return res
}

type browserProfile struct {
	Name string
	Path string
}

// chromiumProfiles finds cookie DBs for every profile under a user-data dir.
func chromiumProfiles(dataDir string) []browserProfile {
	var out []browserProfile
	candidates := []string{
		filepath.Join(dataDir, "Default", "Network", "Cookies"),
		filepath.Join(dataDir, "Default", "Cookies"),
	}
	for _, p := range candidates {
		if fileExists(p) {
			out = append(out, browserProfile{Name: "Default", Path: p})
			break
		}
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if e.Name() == "Default" || strings.HasPrefix(e.Name(), "System Profile") || e.Name() == "Guest Profile" {
			continue
		}
		for _, rel := range [][]string{{"Network", "Cookies"}, {"Cookies"}} {
			path := filepath.Join(append([]string{dataDir, e.Name()}, rel...)...)
			if fileExists(path) {
				out = append(out, browserProfile{Name: e.Name(), Path: path})
				break
			}
		}
	}
	return out
}

func firefoxProfiles(root string) []string {
	var out []string
	// profiles.ini is authoritative when present.
	if b, err := os.ReadFile(filepath.Join(root, "profiles.ini")); err == nil {
		section, path, relative := "", "", true
		flush := func() {
			if path != "" {
				p := path
				if relative {
					p = filepath.Join(root, p)
				}
				out = appendProfile(out, p)
			}
			path, relative = "", true
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "[") {
				flush()
				section = line
				continue
			}
			if !strings.HasPrefix(section, "[Profile") {
				continue
			}
			key, val, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			switch key {
			case "Path":
				path = val
			case "IsRelative":
				relative = val == "1"
			}
		}
		flush()
	}
	// Fallback: glob profile directories.
	for _, rootDir := range []string{root, filepath.Join(root, "Profiles")} {
		matches, _ := filepath.Glob(filepath.Join(rootDir, "*"))
		for _, m := range matches {
			out = appendProfile(out, m)
		}
	}
	return out
}

func appendProfile(list []string, path string) []string {
	if !fileExists(filepath.Join(path, "cookies.sqlite")) {
		return list
	}
	abs, _ := filepath.Abs(path)
	for _, existing := range list {
		if existing == abs {
			return list
		}
	}
	return append(list, abs)
}

func readChromiumCookies(spec chromiumSpec, profile browserProfile) (map[string]string, error) {
	masterKey, keyErr := chromiumMasterKey(spec)
	if keyErr != nil {
		masterKey = nil // DPAPI-only legacy values may still decrypt.
	}
	db, cleanup, err := openCookieDB(profile.Path)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	rows, err := db.Query(`SELECT name, value, encrypted_value, host_key FROM cookies
		WHERE host_key LIKE '%bilibili.com' ORDER BY expires_utc DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询 Cookies 表失败: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, plain, host string
		var encrypted []byte
		if err := rows.Scan(&name, &plain, &encrypted, &host); err != nil {
			continue
		}
		if plain == "" && len(encrypted) > 0 {
			dec, err := decryptChromiumValue(encrypted, masterKey)
			if err != nil {
				continue
			}
			plain = dec
		}
		if plain != "" {
			out[name] = plain
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		if keyErr != nil {
			return nil, fmt.Errorf("未能解密 Cookie: %v", keyErr)
		}
		return nil, errors.New("未找到 B 站 Cookie")
	}
	return out, nil
}

func readFirefoxCookies(profile string) (map[string]string, error) {
	db, cleanup, err := openCookieDB(filepath.Join(profile, "cookies.sqlite"))
	if err != nil {
		return nil, err
	}
	defer cleanup()
	rows, err := db.Query(`SELECT name, value, host FROM moz_cookies
		WHERE host LIKE '%bilibili.com' ORDER BY expiry DESC`)
	if err != nil {
		return nil, fmt.Errorf("查询 moz_cookies 表失败: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, value, host string
		if err := rows.Scan(&name, &value, &host); err != nil {
			continue
		}
		if value != "" {
			out[name] = value
		}
	}
	if len(out) == 0 {
		return nil, errors.New("未找到 B 站 Cookie")
	}
	return out, nil
}

// openCookieDB copies a live browser cookie database (plus WAL files) into a
// temp directory, so a running browser with a locked DB does not block us.
func openCookieDB(src string) (*sql.DB, func(), error) {
	tmpDir, err := os.MkdirTemp("", "bili-cookies-*")
	if err != nil {
		return nil, nil, err
	}
	dst := filepath.Join(tmpDir, filepath.Base(src))
	if err := copyFile(src, dst); err != nil {
		os.RemoveAll(tmpDir)
		return nil, nil, fmt.Errorf("复制 Cookie 数据库失败（浏览器可能正在运行）: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if fileExists(src + suffix) {
			_ = copyFile(src+suffix, dst+suffix)
		}
	}
	db, err := sql.Open("sqlite", dst)
	if err != nil {
		os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	cleanup := func() {
		db.Close()
		os.RemoveAll(tmpDir)
	}
	return db, cleanup, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// mergeCookies merges src into dst and reports whether a usable session was
// found. Only bilibili auth cookies are copied.
func mergeCookies(dst, src map[string]string) bool {
	wanted := map[string]bool{
		"SESSDATA": true, "bili_jct": true, "DedeUserID": true,
		"buvid3": true, "buvid4": true, "DedeUserID__ckMd5": true,
	}
	foundSession := false
	for k, v := range src {
		if !wanted[k] || v == "" {
			continue
		}
		if _, exists := dst[k]; !exists {
			dst[k] = v
		}
		if k == "SESSDATA" {
			foundSession = true
		}
	}
	return foundSession && strings.TrimSpace(dst["SESSDATA"]) != ""
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// ---- Chromium decryption -------------------------------------------------

func decryptChromiumValue(encrypted, masterKey []byte) (string, error) {
	prefix := ""
	if len(encrypted) >= 3 {
		prefix = string(encrypted[:3])
	}
	payload := encrypted
	if prefix == "v10" || prefix == "v11" || prefix == "v20" {
		payload = encrypted[3:]
	}
	if prefix == "v20" {
		return "", errors.New("Cookie 使用 Chrome App-Bound 加密（v20），请使用 --cookie 或 bili login")
	}
	if prefix == "v10" || prefix == "v11" {
		if dec, err := decryptPlatformCookie(payload, masterKey); err == nil {
			return dec, nil
		} else if legacy, lerr := dpapiDecrypt(payload); lerr == nil {
			return string(legacy), nil
		} else {
			return "", err
		}
	}
	if dec, err := dpapiDecrypt(encrypted); err == nil {
		return string(dec), nil
	}
	// Some Firefox-like/plain rows store the value directly.
	if isPrintable(encrypted) {
		return string(encrypted), nil
	}
	return "", errors.New("无法识别的 Cookie 加密格式")
}

func isPrintable(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	return true
}

// ---- Local State key -----------------------------------------------------

type localState struct {
	OSCrypt struct {
		EncryptedKey string `json:"encrypted_key"`
	} `json:"os_crypt"`
}

func readLocalStateKey(dataDir string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, "Local State"))
	if err != nil {
		return nil, fmt.Errorf("读取 Local State 失败: %w", err)
	}
	var ls localState
	if err := json.Unmarshal(b, &ls); err != nil {
		return nil, fmt.Errorf("解析 Local State 失败: %w", err)
	}
	if ls.OSCrypt.EncryptedKey == "" {
		return nil, errors.New("Local State 中没有 os_crypt.encrypted_key")
	}
	key, err := base64Decode(ls.OSCrypt.EncryptedKey)
	if err != nil {
		return nil, err
	}
	return unwrapOSCryptKey(key)
}
