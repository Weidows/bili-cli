package auth

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCredentialStoreRoundTrip(t *testing.T) {
	store := &Store{Dir: t.TempDir()}
	cred := &Credential{
		SessData:    "sess",
		BiliJCT:     "csrf",
		DedeUserID:  "42",
		AcTimeValue: "ac",
	}
	if !cred.HasSession() || !cred.HasWrite() {
		t.Fatal("credential should have session and write capability")
	}
	if err := store.Save(cred); err != nil {
		t.Fatal(err)
	}
	if cred.SavedAt == 0 {
		t.Fatal("Save should set SavedAt")
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil || loaded.SessData != "sess" || loaded.BiliJCT != "csrf" || loaded.UserID() != 42 {
		t.Fatalf("unexpected loaded credential: %+v", loaded)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	again, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if again != nil {
		t.Fatalf("expected nil after Clear, got %+v", again)
	}
}

func TestCredentialFileUsesCompatJSONNames(t *testing.T) {
	store := &Store{Dir: t.TempDir()}
	if err := store.Save(&Credential{SessData: "s", BiliJCT: "j"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(store.CredentialPath())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"sessdata"`, `"bili_` + `jct"`, `"saved_at"`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("credential file missing %s: %s", key, b)
		}
	}
}

func TestLoadRejectsMissingSession(t *testing.T) {
	store := &Store{Dir: t.TempDir()}
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.CredentialPath(), []byte(`{"sessdata":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cred, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cred != nil {
		t.Fatalf("expected nil credential, got %+v", cred)
	}
}

func TestParseCookieString(t *testing.T) {
	raw := "SESSDATA=sess; " + "bili_" + "jct=csrf; DedeUserID=42; buvid3=b3; buvid4=b4; ac_time_value=ac"
	cred := ParseCookieString(raw)
	if cred.SessData != "sess" || cred.BiliJCT != "csrf" || cred.DedeUserID != "42" ||
		cred.Buvid3 != "b3" || cred.Buvid4 != "b4" || cred.AcTimeValue != "ac" {
		t.Fatalf("unexpected parsed credential: %+v", cred)
	}
	if cred.Source != "" {
		t.Fatal("ParseCookieString should not set Source")
	}
	if got := ParseCookieString("foo=bar").CookieHeader(); got != "" {
		t.Fatalf("unexpected header for unrelated cookies: %q", got)
	}
}

func TestCredentialFromCookiesCaseInsensitive(t *testing.T) {
	cred := CredentialFromCookies(map[string]string{
		"sessdata":   "s",
		"BILI_JCT":   "j",
		"dedeuserid": "7",
	})
	if cred.SessData != "s" || cred.BiliJCT != "j" || cred.DedeUserID != "7" {
		t.Fatalf("unexpected credential: %+v", cred)
	}
}

func TestDeviceStoreRoundTrip(t *testing.T) {
	store := &Store{Dir: t.TempDir()}
	dev := &Device{Buvid3: "b3", Buvid4: "b4", BNut: "123"}
	if err := store.SaveDevice(dev); err != nil {
		t.Fatal(err)
	}
	loaded := store.LoadDevice()
	if loaded.Buvid3 != "b3" || loaded.Buvid4 != "b4" || loaded.BNut != "123" {
		t.Fatalf("unexpected device: %+v", loaded)
	}
	if _, err := os.Stat(store.DevicePath()); err != nil {
		t.Fatal(err)
	}
	// Only the expected files should remain (atomic writes clean up temp files).
	entries, err := os.ReadDir(store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
	if filepath.Base(store.CredentialPath()) != "credential.json" {
		t.Fatalf("unexpected credential path: %s", store.CredentialPath())
	}
}

func TestDefaultStoreUsesConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv(ConfigDirEnv, "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	store, err := DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(home, ".config", "bili-cli")
	if store.Dir != wantDir {
		t.Fatalf("Dir = %q, want %q", store.Dir, wantDir)
	}
	if store.LegacyDir != filepath.Join(home, ".bilibili-cli") {
		t.Fatalf("LegacyDir = %q", store.LegacyDir)
	}
}

func TestMigrateLegacy(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".bilibili-cli")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	cred := &Credential{SessData: "s", BiliJCT: "j", DedeUserID: "42", SavedAt: 123}
	writeJSON(t, filepath.Join(legacy, credentialFileName), cred)
	writeJSON(t, filepath.Join(legacy, deviceFileName), &Device{Buvid3: "b3", Buvid4: "b4", BNut: "1"})

	store := &Store{Dir: filepath.Join(home, ".config", "bili-cli"), LegacyDir: legacy}
	migrated, err := store.MigrateLegacy()
	if err != nil {
		t.Fatal(err)
	}
	if !migrated {
		t.Fatal("expected migration")
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil || loaded.SessData != "s" || loaded.SavedAt != 123 {
		t.Fatalf("unexpected migrated credential: %+v", loaded)
	}
	if dev := store.LoadDevice(); dev.Buvid3 != "b3" {
		t.Fatalf("unexpected migrated device: %+v", dev)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy directory should be removed, err=%v", err)
	}
}

func TestLoadFallsBackToLegacy(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".bilibili-cli")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(legacy, credentialFileName), &Credential{SessData: "s", BiliJCT: "j"})

	store := &Store{Dir: filepath.Join(home, ".config", "bili-cli"), LegacyDir: legacy}
	cred, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cred == nil || cred.Source != "legacy" {
		t.Fatalf("expected legacy credential, got %+v", cred)
	}
}

func TestClearRemovesLegacy(t *testing.T) {
	home := t.TempDir()
	legacy := filepath.Join(home, ".bilibili-cli")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(legacy, credentialFileName), &Credential{SessData: "s", BiliJCT: "j"})

	store := &Store{Dir: filepath.Join(home, ".config", "bili-cli"), LegacyDir: legacy}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	cred, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cred != nil {
		t.Fatalf("expected no credential after Clear, got %+v", cred)
	}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
