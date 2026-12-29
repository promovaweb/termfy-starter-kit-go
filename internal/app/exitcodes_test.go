// Tests for exit code uniqueness, descriptions and error classification.
package app_test

import (
	"errors"
	"os"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

func TestExitCodesUniqueAndDescribed(t *testing.T) {
	if app.ExitSuccess != 0 {
		t.Fatalf("expected ExitSuccess=0, got %d", app.ExitSuccess)
	}

	expected := map[string]app.ExitCode{
		"SUCCESS":        app.ExitSuccess,
		"GENERIC_ERROR":  app.ExitGenericError,
		"USAGE":          app.ExitUsage,
		"CONFIG":         app.ExitConfig,
		"CREDENTIALS":    app.ExitCredentials,
		"NETWORK_OR_API": app.ExitNetworkOrAPI,
		"NOT_FOUND":      app.ExitNotFound,
		"PERMISSION":     app.ExitPermission,
		"NO_TTY":         app.ExitNoTTY,
		"MCP":            app.ExitMCP,
		"SERVER":         app.ExitServer,
		"AUTH":           app.ExitAuth,
		"INTERRUPTED":    app.ExitInterrupted,
	}

	seen := map[app.ExitCode]bool{}
	for name, code := range expected {
		if seen[code] {
			t.Fatalf("duplicate exit code %d", code)
		}
		seen[code] = true
		if got := app.ExitCodeName(code); got != name {
			t.Fatalf("ExitCodeName(%d) = %q, want %q", code, got, name)
		}
	}

	descs := app.ExitCodeDescriptions()
	if len(descs) != len(expected) {
		t.Fatalf("ExitCodeDescriptions() has %d entries, want %d", len(descs), len(expected))
	}
	if got := app.ExitCodeName(app.ExitCode(99)); got != "UNKNOWN" {
		t.Fatalf("ExitCodeName(99) = %q, want UNKNOWN", got)
	}
}

func TestAppErrorAndClassifyFSError(t *testing.T) {
	err := app.ErrCredentials("missing", map[string]any{"name": "x"})
	j := err.ToJSON()
	if j.Code != app.ExitCredentials || j.Name != "CREDENTIALS" || j.Message != "missing" || j.Details["name"] != "x" {
		t.Fatalf("unexpected ErrorJSON: %+v", j)
	}

	perm := app.ClassifyFSError(os.ErrPermission, app.ExitConfig, "read")
	if perm.Code != app.ExitPermission {
		t.Fatalf("expected ExitPermission, got %d", perm.Code)
	}
	nf := app.ClassifyFSError(os.ErrNotExist, app.ExitConfig, "read")
	if nf.Code != app.ExitNotFound {
		t.Fatalf("expected ExitNotFound, got %d", nf.Code)
	}
	other := app.ClassifyFSError(errors.New("boom"), app.ExitConfig, "read")
	if other.Code != app.ExitConfig {
		t.Fatalf("expected ExitConfig, got %d", other.Code)
	}
}
