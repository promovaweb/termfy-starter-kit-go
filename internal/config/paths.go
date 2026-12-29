// Package config manages paths, TOML settings and the AES-256-GCM credentials vault.
//
// Everything the binary persists lives in ~/.<bin>/:
//   - settings.toml: preferences in plain text (legacy settings.json migrates automatically)
//   - credentials.json: secrets encrypted with AES-256-GCM
//   - master.key: 32-byte hex master key created on first write (mode 0600)
//
// The <BIN>_HOME environment variable overrides the root directory.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// HomeVariable returns the environment variable name that redirects the data directory.
func HomeVariable() string {
	return app.GetManifest().EnvPrefix + "_HOME"
}

// MasterKeyVariable returns the environment variable name that supplies the master key in hex.
func MasterKeyVariable() string {
	return app.GetManifest().EnvPrefix + "_MASTER_KEY"
}

// BaseDir returns the root of the hidden data directory, honoring <BIN>_HOME when set.
func BaseDir() string {
	if override := strings.TrimSpace(os.Getenv(HomeVariable())); override != "" {
		return override
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "."+app.GetManifest().Bin)
}

// SettingsPath returns the path to settings.toml.
func SettingsPath() string {
	return filepath.Join(BaseDir(), "settings.toml")
}

// LegacySettingsPath returns the path to the legacy settings.json file.
func LegacySettingsPath() string {
	return filepath.Join(BaseDir(), "settings.json")
}

// CredentialsPath returns the path to credentials.json.
func CredentialsPath() string {
	return filepath.Join(BaseDir(), "credentials.json")
}

// MasterKeyPath returns the path to master.key.
func MasterKeyPath() string {
	return filepath.Join(BaseDir(), "master.key")
}

// EnsureBaseDir ensures the base data directory exists with mode 0700.
func EnsureBaseDir() (string, error) {
	base := BaseDir()
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", app.ClassifyFSError(err, app.ExitConfig, fmt.Sprintf("Could not create %s", base))
	}
	return base, nil
}

// Exists reports whether a filesystem path exists without returning an error.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
