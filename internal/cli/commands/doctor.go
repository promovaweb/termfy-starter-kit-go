// Read-only environment diagnostics shared by CLI, MCP and TUI.
package commands

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// DoctorRuntime holds runtime parameters inspected by CollectDoctorChecks.
type DoctorRuntime struct {
	Version string
	Stdin   bool
	Stdout  bool
	GOOS    string
}

// DoctorCheck represents a single diagnostic check item.
type DoctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// DoctorReport is the full output of CollectDoctorChecks.
type DoctorReport struct {
	Checks []DoctorCheck `json:"checks"`
	OK     bool          `json:"ok"`
}

const minGoMajor = 1
const minGoMinor = 27

func goVersionOK(version string) bool {
	v := strings.TrimPrefix(strings.TrimSpace(version), "go")
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minorPart := parts[1]
	for i := 0; i < len(minorPart); i++ {
		if minorPart[i] < '0' || minorPart[i] > '9' {
			minorPart = minorPart[:i]
			break
		}
	}
	minor, err2 := strconv.Atoi(minorPart)
	if err1 != nil || err2 != nil {
		return false
	}
	if major != minGoMajor {
		return major > minGoMajor
	}
	return minor >= minGoMinor
}

// CollectDoctorChecks inspects the runtime, TTYs, directory, settings, master
// key and vault without creating files or exposing secret values.
func CollectDoctorChecks(overrides ...DoctorRuntime) DoctorReport {
	rt := DoctorRuntime{
		Version: strings.TrimPrefix(runtime.Version(), "go"),
		Stdin:   cli.IsTTY(os.Stdin),
		Stdout:  cli.IsTTY(os.Stdout),
		GOOS:    runtime.GOOS,
	}
	if len(overrides) > 0 {
		rt = overrides[0]
		if rt.GOOS == "" {
			rt.GOOS = runtime.GOOS
		}
	}

	checks := make([]DoctorCheck, 0, 9)
	add := func(name, status, detail string) {
		checks = append(checks, DoctorCheck{Name: name, Status: status, Detail: detail})
	}

	goStatus := "fail"
	if goVersionOK(rt.Version) {
		goStatus = "ok"
	}
	add("go", goStatus, fmt.Sprintf("%s; minimum %d.%d", strings.TrimPrefix(rt.Version, "go"), minGoMajor, minGoMinor))

	for _, stream := range []struct {
		name string
		tty  bool
	}{
		{"stdin", rt.Stdin},
		{"stdout", rt.Stdout},
	} {
		if stream.tty {
			add(stream.name, "ok", "TTY available")
		} else {
			add(stream.name, "warn", "Not a TTY")
		}
	}

	inspect := func(name, path string, check func() error, okDetail string) {
		if _, err := os.Stat(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				add(name, "warn", "Not created")
			} else {
				add(name, "fail", "Cannot access file")
			}
			return
		}
		if err := check(); err != nil {
			add(name, "fail", "Unreadable, invalid or incorrectly configured")
			return
		}
		add(name, "ok", okDetail)
	}

	dirOKDetail := "Directory exists; mode 0700"
	if rt.GOOS == "windows" {
		dirOKDetail = "Directory exists"
	}
	inspect("directory", config.BaseDir(), func() error {
		info, err := os.Stat(config.BaseDir())
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New("not a directory")
		}
		if rt.GOOS != "windows" && (info.Mode().Perm()&0o777) != 0o700 {
			return errors.New("invalid directory mode")
		}
		return nil
	}, dirOKDetail)

	inspect("settings", config.SettingsPath(), func() error {
		raw, err := os.ReadFile(config.SettingsPath())
		if err != nil {
			return err
		}
		_, err = config.ParseTOML(string(raw))
		return err
	}, "Readable TOML document")

	source := config.GetMasterKeySource()
	if source == config.MasterKeyNone {
		add("master-key", "warn", string(source))
	} else if _, err := config.GetMasterKey(false, false); err != nil {
		add("master-key", "fail", fmt.Sprintf("%s; unavailable or invalid", source))
	} else {
		add("master-key", "ok", string(source))
	}

	inspect("credentials", config.CredentialsPath(), func() error {
		_, err := config.ReadVault()
		return err
	}, "Vault decrypted successfully")

	m := app.GetManifest()
	add("binary", "ok", fmt.Sprintf("%s %s", m.Bin, m.Version))
	add("platform", "ok", runtime.GOOS+"-"+runtime.GOARCH)

	ok := true
	for _, c := range checks {
		if c.Status == "fail" {
			ok = false
			break
		}
	}
	return DoctorReport{Checks: checks, OK: ok}
}

// DoctorCommand returns the declarative `doctor` command definition.
func DoctorCommand() *cli.Command {
	return &cli.Command{
		Name:        "doctor",
		Description: "Check runtime, terminal, settings, key source and vault readability without changing files.",
		ExitCodes:   []app.ExitCode{app.ExitConfig},
		Run: func(_ *cli.Context) (cli.Result, error) {
			data := CollectDoctorChecks()
			marks := map[string]string{"ok": "✓", "warn": "!", "fail": "✗"}
			lines := make([]string, len(data.Checks))
			for i, c := range data.Checks {
				lines[i] = fmt.Sprintf("%s %s: %s", marks[c.Status], c.Name, c.Detail)
			}
			code := app.ExitSuccess
			if !data.OK {
				code = app.ExitConfig
			}
			return cli.Result{
				Data: data,
				Text: strings.Join(lines, "\n"),
				Code: code,
			}, nil
		},
	}
}
