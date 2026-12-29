//go:build termfytemplate

package template_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// TestMain points the data folder to a temporary one, so a test that forgets
// to isolate itself never writes to the real folder of whoever runs it.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv(app.GetManifest().EnvPrefix+"_HOME", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
