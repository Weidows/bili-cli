package cli

import (
	"strings"
	"testing"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func TestFormatSubtitleTimeline(t *testing.T) {
	items := []biliapi.SubtitleItem{
		{From: 0, To: 1.5, Content: "第一句"},
		{From: 61.5, To: 63.25, Content: "第二句"},
	}
	got := formatSubtitle(items, "timeline")
	want := "[00:00.000 --> 00:01.500] 第一句\n[01:01.500 --> 01:03.250] 第二句"
	if got != want {
		t.Fatalf("timeline = %q, want %q", got, want)
	}
}

func TestFormatSubtitleSRT(t *testing.T) {
	items := []biliapi.SubtitleItem{
		{From: 0, To: 1.5, Content: "a"},
		{From: 3661.25, To: 3662, Content: "b"},
	}
	got := formatSubtitle(items, "srt")
	for _, want := range []string{
		"1\n00:00:00,000 --> 00:00:01,500\na",
		"2\n01:01:01,250 --> 01:01:02,000\nb",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("srt missing %q:\n%s", want, got)
		}
	}
}

func TestFormatSubtitlePlain(t *testing.T) {
	items := []biliapi.SubtitleItem{{Content: "a"}, {Content: "b"}}
	if got := formatSubtitle(items, "plain"); got != "a\nb" {
		t.Fatalf("plain = %q", got)
	}
}

func TestSubtitleTextSkipsBlankLines(t *testing.T) {
	items := []biliapi.SubtitleItem{{Content: "a"}, {Content: "  "}, {Content: "b"}}
	if got := subtitleText(items); got != "a\nb" {
		t.Fatalf("subtitleText = %q", got)
	}
}
