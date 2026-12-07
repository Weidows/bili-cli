package biliapi

import (
	"encoding/json"
	"testing"
)

func TestExtractBVID(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"BV1GJ411x7h7", "BV1GJ411x7h7", true},
		{"https://www.bilibili.com/video/BV1GJ411x7h7/?p=2", "BV1GJ411x7h7", true},
		{"【视频】BV1GJ411x7h7 分享", "BV1GJ411x7h7", true},
		{"bv1GJ411x7h7", "BV1GJ411x7h7", true},
		{"https://b23.tv/abc", "", false},
		{"BV1GJ411x7h7EXTRA", "", false},
		{"av80433022", "", false},
	}
	for _, c := range cases {
		got, ok := ExtractBVID(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ExtractBVID(%q) = (%q,%v), want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestExtractAID(t *testing.T) {
	cases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"av80433022", 80433022, true},
		{"https://www.bilibili.com/video/av80433022", 80433022, true},
		{"AV123", 123, true},
		{"have123", 0, false},
		{"BV1GJ411x7h7", 0, false},
	}
	for _, c := range cases {
		got, ok := ExtractAID(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ExtractAID(%q) = (%d,%v), want (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseClockDuration(t *testing.T) {
	cases := map[string]int{
		"":        0,
		"83":      83,
		"01:23":   83,
		"1:02:03": 3723,
		"7036:23": 422183,
	}
	for in, want := range cases {
		if got := parseClockDuration(in); got != want {
			t.Errorf("parseClockDuration(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestFlexTypes(t *testing.T) {
	var payload struct {
		A flexInt64  `json:"a"`
		B flexInt64  `json:"b"`
		C flexString `json:"c"`
		D flexString `json:"d"`
	}
	if err := json.Unmarshal([]byte(`{"a":"123","b":456,"c":789,"d":"x"}`), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.A.Int64() != 123 || payload.B.Int64() != 456 || string(payload.C) != "789" || string(payload.D) != "x" {
		t.Fatalf("unexpected flex values: %+v", payload)
	}
}
