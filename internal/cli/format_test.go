package cli

import "testing"

func TestFormatDuration(t *testing.T) {
	cases := map[int]string{
		-5:    "00:00",
		0:     "00:00",
		83:    "01:23",
		3599:  "59:59",
		3600:  "1:00:00",
		3723:  "1:02:03",
		36000: "10:00:00",
	}
	for seconds, want := range cases {
		if got := formatDuration(seconds); got != want {
			t.Errorf("formatDuration(%d) = %q, want %q", seconds, got, want)
		}
	}
}

func TestFormatCount(t *testing.T) {
	cases := map[int64]string{
		0:         "0",
		9999:      "9999",
		10000:     "1.0万",
		123456:    "12.3万",
		100000000: "1.0亿",
		109353814: "1.1亿",
	}
	for n, want := range cases {
		if got := formatCount(n); got != want {
			t.Errorf("formatCount(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestTruncateByRunes(t *testing.T) {
	if got := truncate("短标题", 10); got != "短标题" {
		t.Errorf("short string changed: %q", got)
	}
	if got := truncate("一二三四五", 3); got != "一二三…" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate("anything", 0); got != "" {
		t.Errorf("truncate to 0 = %q", got)
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		`a/b\c:d*e?f"g<h>i|j`: "a_b_c_d_e_f_g_h_i_j",
		"  ...title...  ":     "title",
		"":                    "audio",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatSearchDuration(t *testing.T) {
	cases := map[string]string{
		"03:21":   "03:21",
		"37:7":    "37:07",
		"7036:23": "117:16:23",
		"bad":     "bad",
	}
	for in, want := range cases {
		if got := formatSearchDuration(in); got != want {
			t.Errorf("formatSearchDuration(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseUID(t *testing.T) {
	if uid, ok := parseUID("946974"); !ok || uid != 946974 {
		t.Fatalf("parseUID valid = (%d,%v)", uid, ok)
	}
	for _, bad := range []string{"", "abc", "-1", "0"} {
		if _, ok := parseUID(bad); ok {
			t.Errorf("parseUID(%q) should fail", bad)
		}
	}
}

func TestNormalizeLegacyArgs(t *testing.T) {
	got := normalizeLegacyArgs([]string{"video", "-st", "BV1GJ411x7h7"})
	if len(got) != 3 || got[1] != "--subtitle-timeline" {
		t.Fatalf("normalizeLegacyArgs = %v", got)
	}
	// Text arguments of other commands must not be rewritten.
	text := normalizeLegacyArgs([]string{"dynamic-post", "-st"})
	if text[1] != "-st" {
		t.Fatalf("dynamic-post text was rewritten: %v", text)
	}
}
