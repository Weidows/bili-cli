package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/weidows/bili-cli/internal/biliapi"
)

// formatSubtitle renders subtitle items as plain text, timeline or SRT.
func formatSubtitle(items []biliapi.SubtitleItem, format string) string {
	switch format {
	case "srt":
		return subtitleSRT(items)
	case "timeline":
		return subtitleTimeline(items)
	default:
		lines := make([]string, 0, len(items))
		for _, item := range items {
			lines = append(lines, item.Content)
		}
		return strings.Join(lines, "\n")
	}
}

func subtitleTimeline(items []biliapi.SubtitleItem) string {
	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, "[%s --> %s] %s\n", timelineTime(item.From), timelineTime(item.To), item.Content)
	}
	return strings.TrimRight(b.String(), "\n")
}

func subtitleSRT(items []biliapi.SubtitleItem) string {
	var b strings.Builder
	for i, item := range items {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, srtTime(item.From), srtTime(item.To), item.Content)
	}
	return strings.TrimRight(b.String(), "\n")
}

// timelineTime renders MM:SS.mmm.
func timelineTime(seconds float64) string {
	ms := int(math.Round(seconds * 1000))
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%02d:%02d.%03d", ms/60000, (ms/1000)%60, ms%1000)
}

// srtTime renders HH:MM:SS,mmm.
func srtTime(seconds float64) string {
	ms := int(math.Round(seconds * 1000))
	if ms < 0 {
		ms = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3_600_000, (ms/60_000)%60, (ms/1000)%60, ms%1000)
}

// subtitleText joins subtitle lines for the plain-text payload.
func subtitleText(items []biliapi.SubtitleItem) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Content) != "" {
			lines = append(lines, item.Content)
		}
	}
	return strings.Join(lines, "\n")
}

func normalizeSubtitleItems(items []biliapi.SubtitleItem) []subtitleItemPayload {
	out := make([]subtitleItemPayload, 0, len(items))
	for _, item := range items {
		out = append(out, subtitleItemPayload{From: item.From, To: item.To, Content: item.Content})
	}
	return out
}
