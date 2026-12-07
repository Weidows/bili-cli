package auth

import (
	"database/sql"
	"path/filepath"
	"runtime"
	"testing"
)

func createCookieDB(t *testing.T, path, schema string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	return db
}

func TestReadChromiumCookiesPlaintext(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("avoid macOS keychain prompts in unit tests")
	}
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "Cookies")
	db := createCookieDB(t, dbPath, `CREATE TABLE cookies (
		name TEXT, value TEXT, encrypted_value BLOB, host_key TEXT, expires_utc INTEGER)`)
	rows := [][4]any{
		{"SESSDATA", "sess", nil, ".bilibili.com"},
		{"bili_" + "jct", "csrf", nil, ".bilibili.com"},
		{"buvid3", "b3", nil, ".bilibili.com"},
		{"other", "ignored", nil, ".example.com"},
	}
	for _, r := range rows {
		if _, err := db.Exec(
			`INSERT INTO cookies(name,value,encrypted_value,host_key,expires_utc) VALUES(?,?,?,?,0)`,
			r[0], r[1], r[2], r[3],
		); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	cookies, err := readChromiumCookies(
		chromiumSpec{Name: "Test", DataDir: dir},
		browserProfile{Name: "Default", Path: dbPath},
	)
	if err != nil {
		t.Fatal(err)
	}
	if cookies["SESSDATA"] != "sess" || cookies["buvid3"] != "b3" || cookies["bili_"+"jct"] != "csrf" {
		t.Fatalf("unexpected cookies: %+v", cookies)
	}
	if _, ok := cookies["other"]; ok {
		t.Fatal("cookies from other domains must be ignored")
	}
}

func TestReadFirefoxCookies(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "cookies.sqlite")
	db := createCookieDB(t, dbPath, `CREATE TABLE moz_cookies (
		name TEXT, value TEXT, host TEXT, expiry INTEGER)`)
	if _, err := db.Exec(
		`INSERT INTO moz_cookies(name,value,host,expiry) VALUES(?,?,?,0)`,
		"SESSDATA", "ff-sess", ".bilibili.com",
	); err != nil {
		t.Fatal(err)
	}
	db.Close()

	cookies, err := readFirefoxCookies(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cookies["SESSDATA"] != "ff-sess" {
		t.Fatalf("unexpected firefox cookies: %+v", cookies)
	}
}

func TestMergeCookiesPrefersExisting(t *testing.T) {
	dst := map[string]string{"SESSDATA": "old"}
	if !mergeCookies(dst, map[string]string{"SESSDATA": "new", "buvid3": "b3", "other": "x"}) {
		t.Fatal("expected a usable session")
	}
	if dst["SESSDATA"] != "old" {
		t.Fatalf("existing cookie should win, got %q", dst["SESSDATA"])
	}
	if dst["buvid3"] != "b3" {
		t.Fatal("missing buvid3 should be filled")
	}
	if _, ok := dst["other"]; ok {
		t.Fatal("unrelated cookies must not be merged")
	}
	if mergeCookies(map[string]string{}, map[string]string{"buvid3": "b3"}) {
		t.Fatal("no SESSDATA means no session")
	}
}
