// Tests for read-only doctor diagnostics, redaction and exit codes.
package commands_test

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func findCheck(report commands.DoctorReport, name string) (commands.DoctorCheck, bool) {
	for _, c := range report.Checks {
		if c.Name == name {
			return c, true
		}
	}
	return commands.DoctorCheck{}, false
}

func TestDoctorFreshInstallOldGoAndLoosePermissions(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	data := commands.CollectDoctorChecks(commands.DoctorRuntime{Version: "1.27.4", Stdin: false, Stdout: false})
	if !data.OK {
		t.Fatalf("expected fresh install to be ok, got %+v", data)
	}
	mk, ok := findCheck(data, "master-key")
	if !ok || mk.Detail != "none" {
		t.Fatalf("expected master-key detail 'none', got %+v", mk)
	}

	oldGo := commands.CollectDoctorChecks(commands.DoctorRuntime{Version: "1.26.9", Stdin: true, Stdout: true})
	if oldGo.OK {
		t.Fatalf("expected old Go version to fail")
	}

	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	loose := commands.CollectDoctorChecks(commands.DoctorRuntime{Version: "1.27.4", Stdin: true, Stdout: true})
	dirCheck, _ := findCheck(loose, "directory")
	if dirCheck.Status != "fail" {
		t.Fatalf("expected directory check to fail for 0755, got %+v", dirCheck)
	}
}

func TestDoctorCorruptSettingsAndUndecryptableVaultRedactSecrets(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	if err := config.SetCredential("test.token", "private-token-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	origVault, _ := os.ReadFile(config.CredentialsPath())
	if !commands.CollectDoctorChecks().OK {
		t.Fatalf("expected healthy doctor after SetCredential")
	}

	_ = os.WriteFile(config.SettingsPath(), []byte("private-invalid-toml"), 0o600)
	t.Setenv(config.MasterKeyVariable(), strings.Repeat("00", 32))

	data := commands.CollectDoctorChecks()
	if data.OK {
		t.Fatalf("expected doctor failure")
	}
	credCheck, _ := findCheck(data, "credentials")
	if credCheck.Status != "fail" {
		t.Fatalf("expected credentials fail, got %+v", credCheck)
	}
	rawJSON, _ := json.Marshal(data)
	if strings.Contains(string(rawJSON), "private") {
		t.Fatalf("doctor leaked private content: %s", string(rawJSON))
	}
	afterVault, _ := os.ReadFile(config.CredentialsPath())
	if string(afterVault) != string(origVault) {
		t.Fatalf("doctor modified credentials.json")
	}

	cmd := commands.DoctorCommand()
	res, err := cmd.Run(&cli.Context{})
	if err != nil {
		t.Fatalf("DoctorCommand.Run: %v", err)
	}
	if res.Code != app.ExitConfig {
		t.Fatalf("expected ExitConfig, got %d", res.Code)
	}
	if !strings.Contains(res.RenderText(), "✗ settings") {
		t.Fatalf("expected '✗ settings' in output, got:\n%s", res.RenderText())
	}
}

func TestDoctorCLIExitCodesWithoutTTY(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	t.Setenv("NO_COLOR", "1")

	var stdout, stderr bytes.Buffer
	code := commands.RunWithIO([]string{"doctor", "--json"}, cli.IO{Stdout: &stdout, Stderr: &stderr})
	if code != app.ExitSuccess {
		t.Fatalf("expected ExitSuccess, got %d (out=%s err=%s)", code, stdout.String(), stderr.String())
	}

	_ = os.WriteFile(config.SettingsPath(), []byte("invalid = ["), 0o600)
	stdout.Reset()
	stderr.Reset()
	code = commands.RunWithIO([]string{"doctor", "--json"}, cli.IO{Stdout: &stdout, Stderr: &stderr})
	if code != app.ExitConfig {
		t.Fatalf("expected ExitConfig on corrupt settings, got %d", code)
	}
}

func TestDoctorDirectoryCheckWindowsIgnoresPOSIXMode(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	winReport := commands.CollectDoctorChecks(commands.DoctorRuntime{Version: "1.27.4", Stdin: true, Stdout: true, GOOS: "windows"})
	winDir, ok := findCheck(winReport, "directory")
	if !ok || winDir.Status != "ok" {
		t.Fatalf("expected windows directory check ok on 0755, got %+v", winDir)
	}

	linuxReport := commands.CollectDoctorChecks(commands.DoctorRuntime{Version: "1.27.4", Stdin: true, Stdout: true, GOOS: "linux"})
	linuxDir, ok := findCheck(linuxReport, "directory")
	if !ok || linuxDir.Status != "fail" {
		t.Fatalf("expected linux directory check fail on 0755, got %+v", linuxDir)
	}
}
