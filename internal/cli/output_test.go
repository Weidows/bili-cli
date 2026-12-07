package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/weidows/bili-cli/internal/biliapi"
)

func TestEmitJSONEnvelope(t *testing.T) {
	var out bytes.Buffer
	a := &App{Out: &out, Err: &out, Format: "json"}
	emitted, err := a.emit(map[string]any{"value": 1})
	if err != nil || !emitted {
		t.Fatalf("emit = (%v,%v)", emitted, err)
	}
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || env.SchemaVersion != "1" || env.Error != nil {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}

func TestEmitYAMLEnvelope(t *testing.T) {
	var out bytes.Buffer
	a := &App{Out: &out, Err: &out, Format: "yaml"}
	if _, err := a.emit(map[string]any{"value": 1}); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"ok: true", `schema_version: "1"`, "data:"} {
		if !strings.Contains(text, want) {
			t.Errorf("YAML missing %q:\n%s", want, text)
		}
	}
}

func TestEmitErrorEnvelope(t *testing.T) {
	var out bytes.Buffer
	a := &App{Out: &out, Err: &out, Format: "json"}
	a.emitError(biliapi.NewError(biliapi.KindNotFound, "未找到"))
	var env Envelope
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.OK || env.Error == nil || env.Error.Code != "not_found" || env.Error.Message != "未找到" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}

func TestResolveFormat(t *testing.T) {
	t.Setenv("OUTPUT", "")
	a := &App{Out: &bytes.Buffer{}, JSONFlag: true, YAMLFlag: true}
	if err := a.resolveFormat(); err == nil {
		t.Fatal("expected conflict error")
	}

	a = &App{Out: &bytes.Buffer{}, JSONFlag: true}
	if err := a.resolveFormat(); err != nil || a.Format != "json" {
		t.Fatalf("json format = %q, err=%v", a.Format, err)
	}

	t.Setenv("OUTPUT", "rich")
	a = &App{Out: &bytes.Buffer{}}
	if err := a.resolveFormat(); err != nil || a.Format != "" {
		t.Fatalf("rich format = %q, err=%v", a.Format, err)
	}

	t.Setenv("OUTPUT", "")
	a = &App{Out: &bytes.Buffer{}}
	if err := a.resolveFormat(); err != nil || a.Format != "yaml" {
		t.Fatalf("non-TTY default should be yaml, got %q", a.Format)
	}
}
