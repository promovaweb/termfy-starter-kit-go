//go:build termfytemplate

// Compile test for every template stub. Run with:
//
//	go test -tags termfytemplate ./template/...
//
// Without the tag the stubs stay out of the binary and this test does not run.
package template_test

import (
	"testing"

	templcommand "github.com/promovaweb/termfy-starter-kit-go/template/command"
	templdb "github.com/promovaweb/termfy-starter-kit-go/template/db"
	templscreen "github.com/promovaweb/termfy-starter-kit-go/template/screen"
	templtool "github.com/promovaweb/termfy-starter-kit-go/template/tool"
)

// TestStubsCompile references the stub entry points so a broken internal API
// fails this test instead of surprising the first derived project.
func TestStubsCompile(t *testing.T) {
	if cmd := templcommand.ExampleCommand(); cmd == nil || cmd.Name != "example" {
		t.Fatalf("command stub: %v", cmd)
	}
	if cmd := templdb.DBCommand(); cmd == nil || cmd.Name != "db" {
		t.Fatalf("db command stub: %v", cmd)
	}
	if s := templscreen.NewExample(); s == nil || s.ID() != "example" {
		t.Fatalf("screen stub: %v", s)
	}
	// RegisterExampleTools needs a server; referencing it checks its signature.
	_ = templtool.RegisterExampleTools
}
