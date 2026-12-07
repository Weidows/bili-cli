package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

// formatDuration renders seconds as MM:SS or H:MM:SS.
func formatDuration(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	if seconds >= 3600 {
		h := seconds / 3600
		m := (seconds % 3600) / 60
		s := seconds % 60
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

// formatCount abbreviates large counters with 万/亿, matching Chinese UI.
func formatCount(n int64) string {
	switch {
	case n >= 100_000_000:
		return fmt.Sprintf("%.1f亿", float64(n)/100_000_000)
	case n >= 10_000:
		return fmt.Sprintf("%.1f万", float64(n)/10_000)
	default:
		return strconv.FormatInt(n, 10)
	}
}

// formatTimestamp renders a local "MM-DD HH:MM" label.
func formatTimestamp(ts int64) string {
	if ts <= 0 {
		return "-"
	}
	return time.Unix(ts, 0).Format("01-02 15:04")
}

// formatISOTimestamp renders a local ISO-8601 timestamp for structured output,
// matching the original Python CLI's datetime.isoformat().
func formatISOTimestamp(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("2006-01-02T15:04:05")
}

func stripHTML(s string) string {
	if !strings.Contains(s, "<") {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(htmlTagPattern.ReplaceAllString(s, ""))
}

// truncate shortens a string by runes, which keeps CJK titles readable.
func truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

var unsafeFilenamePattern = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

// sanitizeFilename makes a video title safe for use as a file name.
func sanitizeFilename(title string) string {
	title = unsafeFilenamePattern.ReplaceAllString(title, "_")
	title = strings.Trim(title, " .")
	runes := []rune(title)
	if len(runes) > 120 {
		runes = runes[:120]
	}
	out := string(runes)
	if out == "" {
		return "audio"
	}
	return out
}

func parseUID(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func humanSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// formatSearchDuration turns Bilibili search's "minutes:seconds" into
// H:MM:SS for very long videos, leaving normal values untouched.
func formatSearchDuration(raw string) string {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return raw
	}
	minutes, err1 := strconv.Atoi(parts[0])
	seconds, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return raw
	}
	if minutes >= 60 {
		return fmt.Sprintf("%d:%02d:%02d", minutes/60, minutes%60, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}
