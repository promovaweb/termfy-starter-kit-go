// Tests for master key rotation, --from-env replacement and atomic rollback.
package config

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

func setupRotateTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(HomeVariable(), dir)
	t.Setenv(MasterKeyVariable(), "")
	return dir
}

func TestRotateRandomKeyPreservesCredentials(t *testing.T) {
	setupRotateTest(t)

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	oldKeyBytes, err := os.ReadFile(MasterKeyPath())
	if err != nil {
		t.Fatalf("read old key: %v", err)
	}
	oldKeyHex := strings.TrimSpace(string(oldKeyBytes))

	res, err := RotateMasterKey(false)
	if err != nil {
		t.Fatalf("RotateMasterKey: %v", err)
	}
	if !res.Rotated || res.Source != "file" {
		t.Fatalf("unexpected rotate result: %+v", res)
	}

	val, err := GetCredential("test.token")
	if err != nil || val != "secret-value" {
		t.Fatalf("GetCredential after rotate: %q, %v", val, err)
	}

	newKeyBytes, _ := os.ReadFile(MasterKeyPath())
	if strings.TrimSpace(string(newKeyBytes)) == oldKeyHex {
		t.Fatalf("expected new key to differ from old key")
	}

	keyInfo, _ := os.Stat(MasterKeyPath())
	vaultInfo, _ := os.Stat(CredentialsPath())
	if keyInfo.Mode().Perm() != 0o600 || vaultInfo.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got key=%o vault=%o", keyInfo.Mode().Perm(), vaultInfo.Mode().Perm())
	}

	var env EncryptedEnvelope
	rawVault, _ := os.ReadFile(CredentialsPath())
	_ = json.Unmarshal(rawVault, &env)
	oldKey, _ := hex.DecodeString(oldKeyHex)
	if _, err := Decrypt(env, oldKey); err == nil {
		t.Fatalf("expected old key to fail decryption")
	}
}

func TestRotateFromEnv(t *testing.T) {
	setupRotateTest(t)

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	newHex := strings.Repeat("12", 32)
	t.Setenv(MasterKeyVariable(), newHex)

	res, err := RotateMasterKey(true)
	if err != nil || !res.Rotated || res.Source != "env" {
		t.Fatalf("RotateMasterKey(true): %+v, %v", res, err)
	}
	if val, err := GetCredential("test.token"); err != nil || val != "secret-value" {
		t.Fatalf("GetCredential: %q, %v", val, err)
	}
	diskKey, _ := os.ReadFile(MasterKeyPath())
	if strings.TrimSpace(string(diskKey)) != newHex {
		t.Fatalf("expected disk key %s, got %s", newHex, strings.TrimSpace(string(diskKey)))
	}
	t.Setenv(MasterKeyVariable(), "")
	if val, err := GetCredential("test.token"); err != nil || val != "secret-value" {
		t.Fatalf("GetCredential without env: %q, %v", val, err)
	}
}

func TestRotateInvalidEnvKeyLeavesFilesUntouched(t *testing.T) {
	setupRotateTest(t)

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	origKey, _ := os.ReadFile(MasterKeyPath())
	origVault, _ := os.ReadFile(CredentialsPath())

	for _, bad := range []string{"", "invalid", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64)} {
		t.Setenv(MasterKeyVariable(), bad)
		if _, err := RotateMasterKey(true); err == nil {
			t.Fatalf("expected error for invalid env key %q", bad)
		}
		gotKey, _ := os.ReadFile(MasterKeyPath())
		gotVault, _ := os.ReadFile(CredentialsPath())
		if string(gotKey) != string(origKey) || string(gotVault) != string(origVault) {
			t.Fatalf("files modified on invalid key %q", bad)
		}
	}
}

func TestRotateMissingVaultOrKeyReturnsCredentials(t *testing.T) {
	setupRotateTest(t)

	_, err := RotateMasterKey(false)
	if appErr := app.AsError(err); appErr == nil || appErr.Code != app.ExitCredentials {
		t.Fatalf("expected ExitCredentials with no vault, got %v", err)
	}

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	_ = os.Remove(MasterKeyPath())
	_, err = RotateMasterKey(false)
	if appErr := app.AsError(err); appErr == nil || appErr.Code != app.ExitCredentials {
		t.Fatalf("expected ExitCredentials with missing master.key, got %v", err)
	}
}

func TestRotateCurrentEnvKeyToDiskKey(t *testing.T) {
	setupRotateTest(t)
	t.Setenv(MasterKeyVariable(), strings.Repeat("34", 32))

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	if _, err := RotateMasterKey(false); err != nil {
		t.Fatalf("RotateMasterKey: %v", err)
	}
	if val, err := GetCredential("test.token"); err != nil || val != "secret-value" {
		t.Fatalf("GetCredential after rotate: %q, %v", val, err)
	}
}

func TestRotateFailedVaultReplacementRollsBackAtomically(t *testing.T) {
	dir := setupRotateTest(t)

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	origKey, _ := os.ReadFile(MasterKeyPath())
	origVault, _ := os.ReadFile(CredentialsPath())

	origRename := renameFile
	t.Cleanup(func() { renameFile = origRename })
	renameFile = func(from, to string) error {
		if to == CredentialsPath() {
			return errors.New("injected replacement failure")
		}
		return origRename(from, to)
	}

	_, err := RotateMasterKey(false)
	if appErr := app.AsError(err); appErr == nil || appErr.Code != app.ExitCredentials {
		t.Fatalf("expected ExitCredentials, got %v", err)
	}
	gotKey, _ := os.ReadFile(MasterKeyPath())
	gotVault, _ := os.ReadFile(CredentialsPath())
	if string(gotKey) != string(origKey) || string(gotVault) != string(origVault) {
		t.Fatalf("expected key and vault to be restored")
	}
	if val, err := GetCredential("test.token"); err != nil || val != "secret-value" {
		t.Fatalf("GetCredential after rollback: %q, %v", val, err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".rotate-") {
			t.Fatalf("unexpected leftover staging dir %s", e.Name())
		}
	}
}

func TestRotateFailedRollbackRetainsRecoveryKey(t *testing.T) {
	dir := setupRotateTest(t)

	if err := SetCredential("test.token", "secret-value"); err != nil {
		t.Fatalf("SetCredential: %v", err)
	}
	origKey, _ := os.ReadFile(MasterKeyPath())
	origVault, _ := os.ReadFile(CredentialsPath())

	origRename := renameFile
	t.Cleanup(func() { renameFile = origRename })
	renameFile = func(from, to string) error {
		if to == CredentialsPath() || strings.HasSuffix(from, "previous.key") {
			return errors.New("injected filesystem failure")
		}
		return origRename(from, to)
	}

	_, err := RotateMasterKey(false)
	if err == nil || !strings.Contains(err.Error(), "Key rollback failed") {
		t.Fatalf("expected rollback failure message, got %v", err)
	}
	gotVault, _ := os.ReadFile(CredentialsPath())
	if string(gotVault) != string(origVault) {
		t.Fatalf("expected vault to remain unchanged")
	}

	entries, _ := os.ReadDir(dir)
	var backupDir string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".rotate-") {
			backupDir = e.Name()
			break
		}
	}
	if backupDir == "" {
		t.Fatalf("expected .rotate-* recovery directory")
	}
	recoveryKey := filepath.Join(dir, backupDir, "previous.key")
	gotRecovery, err := os.ReadFile(recoveryKey)
	if err != nil || string(gotRecovery) != string(origKey) {
		t.Fatalf("unexpected recovery key content: %v", err)
	}
	info, _ := os.Stat(recoveryKey)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 on recovery key, got %o", info.Mode().Perm())
	}

	if err := origRename(recoveryKey, MasterKeyPath()); err != nil {
		t.Fatalf("restore recovery key: %v", err)
	}
	if val, err := GetCredential("test.token"); err != nil || val != "secret-value" {
		t.Fatalf("GetCredential after manual recovery: %q, %v", val, err)
	}
}
