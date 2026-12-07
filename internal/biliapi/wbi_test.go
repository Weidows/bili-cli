package biliapi

import (
	"strings"
	"testing"
)

func TestMixinKeyKnownVector(t *testing.T) {
	img := "7cd084941338484aae1ad9425b84077c"
	sub := "4932caff0ff746eab6f01bf08b70ac45"
	want := "ea1db124af3c7062474693fa704f4ff8"
	if got := MixinKey(img, sub); got != want {
		t.Fatalf("MixinKey = %q, want %q", got, want)
	}
}

func TestSignParamsDocumentVector(t *testing.T) {
	img := "7cd084941338484aae1ad9425b84077c"
	sub := "4932caff0ff746eab6f01bf08b70ac45"
	params := map[string]string{"foo": "114", "bar": "514", "zab": "1919810"}
	query, err := SignParams(params, img, sub, 1702204169)
	if err != nil {
		t.Fatal(err)
	}
	want := "w_rid=8f6f2b5b3d485fe1886cec6a0be8c5d4"
	if !strings.Contains(query, want) {
		t.Fatalf("query %q does not contain %q", query, want)
	}
	if !strings.Contains(query, "wts=1702204169") {
		t.Fatalf("query missing wts: %q", query)
	}
}

func TestEncodeURIComponent(t *testing.T) {
	cases := map[string]string{
		"one one four": "one%20one%20four",
		"五一四":          "%E4%BA%94%E4%B8%80%E5%9B%9B",
		"a+b&c=d":      "a%2Bb%26c%3Dd",
		"~-_.!*'()":    "~-_.!*'()",
	}
	for in, want := range cases {
		if got := EncodeURIComponent(in); got != want {
			t.Errorf("EncodeURIComponent(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilterWBIValue(t *testing.T) {
	got := filterWBIValue("a!b'c(d)e*f")
	if got != "abcdef" {
		t.Fatalf("filterWBIValue = %q", got)
	}
}

func TestMixinKeyRejectsShortKey(t *testing.T) {
	if got := MixinKey("short", "key"); got != "" {
		t.Fatalf("expected empty key, got %q", got)
	}
}
