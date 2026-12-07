package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/weidows/bili-cli/internal/biliapi"
)

const schemaVersion = "1"

// Envelope is the stable machine-readable output schema shared with the
// upstream Python CLI.
type Envelope struct {
	OK            bool          `json:"ok" yaml:"ok"`
	SchemaVersion string        `json:"schema_version" yaml:"schema_version"`
	Data          any           `json:"data,omitempty" yaml:"data,omitempty"`
	Error         *ErrorPayload `json:"error,omitempty" yaml:"error,omitempty"`
}

// ErrorPayload describes a structured error.
type ErrorPayload struct {
	Code    string `json:"code" yaml:"code"`
	Message string `json:"message" yaml:"message"`
	Details any    `json:"details,omitempty" yaml:"details,omitempty"`
}

// resolveFormat picks the output format: explicit flags win, then the OUTPUT
// environment variable, then non-TTY auto-YAML, then human rendering.
func (a *App) resolveFormat() error {
	if a.JSONFlag && a.YAMLFlag {
		return biliapi.NewError(biliapi.KindInvalidInput, "不能同时使用 --json 和 --yaml")
	}
	if a.JSONFlag {
		a.Format = "json"
		return nil
	}
	if a.YAMLFlag {
		a.Format = "yaml"
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("OUTPUT"))) {
	case "json":
		a.Format = "json"
		return nil
	case "yaml":
		a.Format = "yaml"
		return nil
	case "rich":
		a.Format = ""
		return nil
	}
	if !isTTY(a.Out) {
		a.Format = "yaml"
	}
	return nil
}

// emit writes a success envelope when structured output is active. It returns
// false when the caller should render human output instead.
func (a *App) emit(data any) (bool, error) {
	if a.Format == "" {
		return false, nil
	}
	return true, a.writeEnvelope(Envelope{
		OK:            true,
		SchemaVersion: schemaVersion,
		Data:          data,
	})
}

func (a *App) writeEnvelope(env Envelope) error {
	switch a.Format {
	case "json":
		enc := json.NewEncoder(a.Out)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(env)
	case "yaml":
		enc := yaml.NewEncoder(a.Out)
		enc.SetIndent(2)
		if err := enc.Encode(env); err != nil {
			return err
		}
		return enc.Close()
	}
	return nil
}

// emitError renders an error as a structured envelope or a human line.
func (a *App) emitError(err error) {
	if a.Format != "" {
		env := Envelope{
			OK:            false,
			SchemaVersion: schemaVersion,
			Error: &ErrorPayload{
				Code:    string(biliapi.KindOf(err)),
				Message: err.Error(),
			},
		}
		if werr := a.writeEnvelope(env); werr != nil {
			fmt.Fprintf(a.Err, "❌ %s\n", werr)
		}
		return
	}
	fmt.Fprintf(a.Err, "❌ %s\n", err)
}

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}

func isTTYReader(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	if err != nil {
		return false
	}
	return st.Mode()&os.ModeCharDevice != 0
}
