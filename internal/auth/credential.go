// Package auth manages Bilibili credentials: persistence, cookie parsing,
// browser cookie import and QR-code login.
package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ConfigDirEnv overrides the directory where credentials are stored.
const ConfigDirEnv = "BILI_CONFIG_DIR"

const (
	credentialFileName = "credential.json"
	deviceFileName     = "buvid.json"
	dirPerm            = 0o700
	filePerm           = 0o600
)

// Credential is a Bilibili web session. JSON field names are compatible with
// the upstream Python CLI so existing logins keep working.
type Credential struct {
	SessData    string `json:"sessdata"`
	BiliJCT     string `json:"bili_jct"`
	AcTimeValue string `json:"ac_time_value,omitempty"`
	Buvid3      string `json:"buvid3,omitempty"`
	Buvid4      string `json:"buvid4,omitempty"`
	DedeUserID  string `json:"dedeuserid,omitempty"`
	SavedAt     int64  `json:"saved_at,omitempty"`

	// Source describes where the credential came from (for verbose logs).
	Source string `json:"-"`
}

// HasSession reports whether the credential can authenticate reads.
func (c *Credential) HasSession() bool {
	return c != nil && strings.TrimSpace(c.SessData) != ""
}

// HasWrite reports whether the credential can perform CSRF-protected writes.
func (c *Credential) HasWrite() bool {
	return c.HasSession() && strings.TrimSpace(c.BiliJCT) != ""
}

// UserID returns DedeUserID as an integer, or 0 when unknown.
func (c *Credential) UserID() int64 {
	if c == nil {
		return 0
	}
	return parseInt64(c.DedeUserID)
}

// Cookies returns the credential cookies in a stable order.
func (c *Credential) Cookies() [][2]string {
	if c == nil {
		return nil
	}
	fields := [][2]string{
		{"SESSDATA", c.SessData},
		{"bili_jct", c.BiliJCT},
		{"DedeUserID", c.DedeUserID},
	}
	out := make([][2]string, 0, len(fields))
	for _, f := range fields {
		if strings.TrimSpace(f[1]) != "" {
			out = append(out, f)
		}
	}
	return out
}

// CookieHeader renders the credential as a Cookie header value.
func (c *Credential) CookieHeader() string {
	parts := c.Cookies()
	if len(parts) == 0 {
		return ""
	}
	ss := make([]string, 0, len(parts))
	for _, p := range parts {
		ss = append(ss, p[0]+"="+p[1])
	}
	return strings.Join(ss, "; ")
}

// Clone returns a shallow copy so callers can merge device cookies without
// mutating the stored credential.
func (c *Credential) Clone() *Credential {
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

// ParseCookieString accepts a "Cookie:" header value (or a Netscape-style
// single line) and extracts the fields this CLI understands. Unknown cookies
// are ignored. It never fails: an empty result just means nothing usable.
func ParseCookieString(raw string) *Credential {
	c := &Credential{}
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(strings.Trim(v, `"`))
		switch strings.ToLower(k) {
		case "sessdata":
			c.SessData = v
		case "bili_jct":
			c.BiliJCT = v
		case "dedeuserid", "dedeuserid__ckmd5":
			if !strings.Contains(strings.ToLower(k), "ckmd5") {
				c.DedeUserID = v
			}
		case "ac_time_value":
			c.AcTimeValue = v
		case "buvid3":
			c.Buvid3 = v
		case "buvid4":
			c.Buvid4 = v
		}
	}
	return c
}

// CredentialFromCookies converts a cookie map (as returned by browser import)
// into a Credential. The lookup is case-insensitive.
func CredentialFromCookies(cookies map[string]string) *Credential {
	get := func(names ...string) string {
		for _, n := range names {
			for k, v := range cookies {
				if strings.EqualFold(k, n) {
					return v
				}
			}
		}
		return ""
	}
	return &Credential{
		SessData:    get("SESSDATA"),
		BiliJCT:     get("bili_jct"),
		DedeUserID:  get("DedeUserID"),
		AcTimeValue: get("ac_time_value"),
		Buvid3:      get("buvid3"),
		Buvid4:      get("buvid4"),
		SavedAt:     time.Now().Unix(),
	}
}

// Store persists credentials and device cookies under ~/.config/bili-cli
// (or $XDG_CONFIG_HOME/bili-cli / $BILI_CONFIG_DIR). The original
// ~/.bilibili-cli location is kept as a legacy fallback and migrated on first
// use, so existing Python CLI logins keep working.
type Store struct {
	Dir       string
	LegacyDir string
}

// DefaultStore resolves the configuration directory.
func DefaultStore() (*Store, error) {
	if dir := strings.TrimSpace(os.Getenv(ConfigDirEnv)); dir != "" {
		return &Store{Dir: dir}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("无法确定用户目录: %w", err)
	}
	base := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, "bili-cli")
	legacy := filepath.Join(home, ".bilibili-cli")
	if filepath.Clean(legacy) == filepath.Clean(dir) {
		legacy = ""
	}
	return &Store{Dir: dir, LegacyDir: legacy}, nil
}

func (s *Store) CredentialPath() string { return filepath.Join(s.Dir, credentialFileName) }
func (s *Store) DevicePath() string     { return filepath.Join(s.Dir, deviceFileName) }

// LegacyCredentialPath returns the legacy credential path, or "" if unused.
func (s *Store) LegacyCredentialPath() string {
	if s.LegacyDir == "" {
		return ""
	}
	return filepath.Join(s.LegacyDir, credentialFileName)
}

// Load reads the saved credential, falling back to the legacy directory. It
// returns (nil, nil) when no file exists.
func (s *Store) Load() (*Credential, error) {
	c, err := loadCredentialFile(s.CredentialPath())
	if c != nil || err != nil {
		return c, err
	}
	if s.LegacyDir != "" {
		c, err = loadCredentialFile(filepath.Join(s.LegacyDir, credentialFileName))
		if c != nil {
			c.Source = "legacy"
		}
		return c, err
	}
	return nil, nil
}

func loadCredentialFile(path string) (*Credential, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取凭证失败: %w", err)
	}
	var c Credential
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("解析凭证失败 (%s): %w", path, err)
	}
	if !c.HasSession() {
		return nil, nil
	}
	c.Source = "saved"
	return &c, nil
}

// MigrateLegacy moves credentials and fingerprint cookies from the old
// ~/.bilibili-cli directory into the new location. It is a no-op when the
// latter already contains a credential.
func (s *Store) MigrateLegacy() (bool, error) {
	if s.LegacyDir == "" {
		return false, nil
	}
	migrated := false
	var firstErr error

	if _, err := os.Stat(s.CredentialPath()); errors.Is(err, os.ErrNotExist) {
		legacyCred := filepath.Join(s.LegacyDir, credentialFileName)
		cred, err := loadCredentialFile(legacyCred)
		if err != nil {
			firstErr = err
		} else if cred != nil {
			if err := s.Save(cred); err != nil {
				return false, err
			}
			if err := os.Remove(legacyCred); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
				firstErr = err
			}
			migrated = true
		}
	}

	if _, err := os.Stat(s.DevicePath()); errors.Is(err, os.ErrNotExist) {
		legacyDev := filepath.Join(s.LegacyDir, deviceFileName)
		if dev, ok := loadDeviceFile(legacyDev); ok {
			if err := s.SaveDevice(dev); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				_ = os.Remove(legacyDev)
				migrated = true
			}
		}
	}

	if migrated {
		_ = os.Remove(s.LegacyDir) // only succeeds when empty
	}
	return migrated, firstErr
}

// Save writes the credential atomically with owner-only permissions.
func (s *Store) Save(c *Credential) error {
	if c == nil || !c.HasSession() {
		return errors.New("拒绝保存空凭证")
	}
	if c.SavedAt == 0 {
		c.SavedAt = time.Now().Unix()
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, dirPerm); err != nil {
		return fmt.Errorf("创建配置目录失败: %w", err)
	}
	return writeFileAtomic(s.CredentialPath(), b, filePerm)
}

// Clear removes the saved credential (including the legacy copy); a missing
// file is not an error.
func (s *Store) Clear() error {
	paths := []string{s.CredentialPath()}
	if legacy := s.LegacyCredentialPath(); legacy != "" {
		paths = append(paths, legacy)
	}
	var firstErr error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// LoadDevice reads cached anonymous fingerprint cookies, falling back to the
// legacy directory.
func (s *Store) LoadDevice() *Device {
	if d, ok := loadDeviceFile(s.DevicePath()); ok {
		return d
	}
	if s.LegacyDir != "" {
		if d, ok := loadDeviceFile(filepath.Join(s.LegacyDir, deviceFileName)); ok {
			return d
		}
	}
	return &Device{}
}

func loadDeviceFile(path string) (*Device, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var d Device
	if json.Unmarshal(b, &d) != nil || d.Buvid3 == "" {
		return nil, false
	}
	return &d, true
}

// SaveDevice persists anonymous fingerprint cookies, best effort.
func (s *Store) SaveDevice(d *Device) error {
	if d == nil || d.Buvid3 == "" {
		return nil
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, dirPerm); err != nil {
		return err
	}
	return writeFileAtomic(s.DevicePath(), b, filePerm)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func parseInt64(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int64(r-'0')
	}
	return n
}
