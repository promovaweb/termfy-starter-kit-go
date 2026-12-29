// Tests for settings.toml, legacy settings.json migration, AES-256-GCM crypto
// and the credentials vault.
package config_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func setupConfigTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	return dir
}

func TestSettingsDefaultsAndDotNotation(t *testing.T) {
	dir := setupConfigTest(t)

	s, err := config.ReadSettings()
	if err != nil {
		t.Fatalf("ReadSettings failed: %v", err)
	}
	val, ok := config.GetPath(s, "output.format")
	if !ok || val != "text" {
		t.Fatalf("expected output.format=text, got %v (ok=%v)", val, ok)
	}

	config.SetPath(s, "output.format", "json")
	if _, err := config.WriteSettings(s); err != nil {
		t.Fatalf("WriteSettings failed: %v", err)
	}
	if config.SettingsPath() != filepath.Join(dir, "settings.toml") {
		t.Fatalf("unexpected settings path: %s", config.SettingsPath())
	}

	reloaded, err := config.ReadSettings()
	if err != nil {
		t.Fatalf("ReadSettings reload failed: %v", err)
	}
	if got, _ := config.GetPath(reloaded, "output.format"); got != "json" {
		t.Fatalf("expected output.format=json, got %v", got)
	}
}

func TestSettingsLegacyMigrationAndServerKeyPreservation(t *testing.T) {
	dir := setupConfigTest(t)

	legacy := filepath.Join(dir, "settings.json")
	raw := `{"output":{"format":"json"},"server":{"host":"0.0.0.0","port":44870}}`
	if err := os.WriteFile(legacy, []byte(raw), 0o600); err != nil {
		t.Fatalf("write legacy settings.json: %v", err)
	}

	s, err := config.ReadSettings()
	if err != nil {
		t.Fatalf("ReadSettings migration failed: %v", err)
	}
	if got, _ := config.GetPath(s, "output.format"); got != "json" {
		t.Fatalf("expected migrated output.format=json, got %v", got)
	}
	if got, _ := config.GetPath(s, "server.host"); got != "0.0.0.0" {
		t.Fatalf("expected preserved server.host=0.0.0.0, got %v", got)
	}
	if !config.Exists(config.SettingsPath()) {
		t.Fatalf("expected settings.toml to exist after migration")
	}
	if !config.Exists(legacy + ".bak") {
		t.Fatalf("expected settings.json.bak to exist after migration")
	}
}

func TestConvertValueRemoveAndFlatten(t *testing.T) {
	setupConfigTest(t)

	if v, err := config.ConvertValue("output.colors", "no"); err != nil || v != false {
		t.Fatalf("expected false, got %v, %v", v, err)
	}
	if v, err := config.ConvertValue("output.colors", "1"); err != nil || v != true {
		t.Fatalf("expected true, got %v, %v", v, err)
	}
	if _, err := config.ConvertValue("tui.theme", "purple"); err == nil || !strings.Contains(err.Error(), "accepts only") {
		t.Fatalf("expected enum error, got %v", err)
	}
	if v, err := config.ConvertValue("free.key", "x"); err != nil || v != "x" {
		t.Fatalf("expected free key string, got %v, %v", v, err)
	}

	s := config.Settings{"a": map[string]any{"b": 1, "c": 2}, "d": true}
	if !config.RemovePath(s, "a.b") {
		t.Fatalf("expected RemovePath(a.b) to return true")
	}
	if config.RemovePath(s, "a.b") {
		t.Fatalf("expected second RemovePath(a.b) to return false")
	}
	flat := config.Flatten(s)
	if len(flat) != 2 || flat[0].Key != "a.c" || flat[1].Key != "d" {
		t.Fatalf("unexpected flatten result: %+v", flat)
	}
}

func TestCryptoEncryptDecrypt(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	env, err := config.Encrypt("secret", key)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if env.Algorithm != "aes-256-gcm" || env.Version != 1 {
		t.Fatalf("unexpected envelope metadata: %+v", env)
	}
	plain, err := config.Decrypt(env, key)
	if err != nil || plain != "secret" {
		t.Fatalf("Decrypt failed: %q, %v", plain, err)
	}

	wrongKey := bytes.Repeat([]byte{8}, 32)
	_, err = config.Decrypt(env, wrongKey)
	appErr := app.AsError(err)
	if appErr == nil || appErr.Code != app.ExitCredentials {
		t.Fatalf("expected ExitCredentials on wrong key, got %v", err)
	}
}

func TestCredentialsCRUDReservedAndLock(t *testing.T) {
	setupConfigTest(t)

	if err := config.SetCredential("openai.api_key", "sk-1234567890abcdef"); err != nil {
		t.Fatalf("SetCredential failed: %v", err)
	}
	raw, err := os.ReadFile(config.CredentialsPath())
	if err != nil {
		t.Fatalf("read credentials.json: %v", err)
	}
	if strings.Contains(string(raw), "sk-1234567890abcdef") {
		t.Fatalf("secret leaked in credentials.json")
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil || env["algorithm"] != "aes-256-gcm" {
		t.Fatalf("unexpected envelope JSON: %s", string(raw))
	}

	names, err := config.ListCredentials()
	if err != nil || len(names) != 1 || names[0] != "openai.api_key" {
		t.Fatalf("unexpected list: %v, %v", names, err)
	}
	val, err := config.GetCredential("openai.api_key")
	if err != nil || val != "sk-1234567890abcdef" {
		t.Fatalf("unexpected value: %q, %v", val, err)
	}
	if matched, _ := regexp.MatchString(`^sk-1\*+ef$`, config.Mask("sk-1234567890abcdef")); !matched {
		t.Fatalf("unexpected mask: %s", config.Mask("sk-1234567890abcdef"))
	}
	if st := config.VaultStatus(); st.MasterKeySource != config.MasterKeyFile {
		t.Fatalf("expected masterKeySource=file, got %s", st.MasterKeySource)
	}
	info, err := os.Stat(config.MasterKeyPath())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected master.key mode 0600, got %v (%v)", info, err)
	}

	// Reserved @ entries stay hidden from ListCredentials and survive ClearVault.
	if err := config.UpdateVault(func(v config.Vault) (bool, error) {
		v["@auth/session"] = "internal-token"
		return true, nil
	}); err != nil {
		t.Fatalf("UpdateVault reserved entry failed: %v", err)
	}
	names, _ = config.ListCredentials()
	if len(names) != 1 || names[0] != "openai.api_key" {
		t.Fatalf("reserved entry leaked into ListCredentials: %v", names)
	}
	deleted, err := config.ClearVault()
	if err != nil || !deleted {
		t.Fatalf("ClearVault failed: %v, %v", deleted, err)
	}
	vault, err := config.ReadVault()
	if err != nil || vault["@auth/session"] != "internal-token" || len(vault) != 1 {
		t.Fatalf("expected reserved entry to survive ClearVault, got %v, %v", vault, err)
	}

	// Missing credential returns ExitCredentials.
	_, err = config.GetCredential("does.not.exist")
	if appErr := app.AsError(err); appErr == nil || appErr.Code != app.ExitCredentials {
		t.Fatalf("expected ExitCredentials, got %v", err)
	}

	// Stale lock (>15s) is cleaned up automatically.
	lockPath := config.CredentialsPath() + ".lock"
	if err := os.WriteFile(lockPath, []byte{}, 0o600); err != nil {
		t.Fatalf("write stale lock: %v", err)
	}
	oldTime := time.Now().Add(-20 * time.Second)
	if err := os.Chtimes(lockPath, oldTime, oldTime); err != nil {
		t.Fatalf("chtimes stale lock: %v", err)
	}
	if err := config.SetCredential("after.stale", "value-after-stale"); err != nil {
		t.Fatalf("SetCredential after stale lock failed: %v", err)
	}
}

func TestCredentialsEnvKeyAndNameValidation(t *testing.T) {
	setupConfigTest(t)
	t.Setenv(config.MasterKeyVariable(), strings.Repeat("ab", 32))

	if err := config.SetCredential("x.y", "value"); err != nil {
		t.Fatalf("SetCredential with env key failed: %v", err)
	}
	if st := config.VaultStatus(); st.MasterKeySource != config.MasterKeyEnv {
		t.Fatalf("expected masterKeySource=env, got %s", st.MasterKeySource)
	}
	if val, err := config.GetCredential("x.y"); err != nil || val != "value" {
		t.Fatalf("GetCredential failed: %q, %v", val, err)
	}

	if got, err := config.ValidateName("GitHub.Token"); err != nil || got != "github.token" {
		t.Fatalf("ValidateName failed: %q, %v", got, err)
	}
	if _, err := config.ValidateName("with space"); err == nil || !strings.Contains(err.Error(), "Invalid") {
		t.Fatalf("expected invalid name error, got %v", err)
	}
}

func TestWriteSettingsConcurrentGoroutines(t *testing.T) {
	setupConfigTest(t)
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			s := config.DefaultSettings()
			config.SetPath(s, "custom.worker", n)
			if _, err := config.WriteSettings(s); err != nil {
				errCh <- err
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent WriteSettings failed: %v", err)
	}
	if _, err := config.ReadSettings(); err != nil {
		t.Fatalf("ReadSettings after concurrent writes failed: %v", err)
	}
}

func TestClearVaultAndRotateRespectLock(t *testing.T) {
	setupConfigTest(t)
	if err := config.UpdateVault(func(v config.Vault) (bool, error) {
		v["@auth/state"] = "keep-me"
		v["user.key"] = "drop-me"
		return true, nil
	}); err != nil {
		t.Fatalf("seed vault: %v", err)
	}

	// Hold the vault lock in a goroutine and verify ClearVault waits for it
	// rather than unlinking credentials.json outside the lock.
	locked := make(chan struct{})
	release := make(chan struct{})
	lockDone := make(chan error, 1)
	go func() {
		lockDone <- config.WithVaultLock(func() error {
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	clearDone := make(chan error, 1)
	go func() {
		_, err := config.ClearVault()
		clearDone <- err
	}()

	select {
	case err := <-clearDone:
		close(release)
		t.Fatalf("ClearVault returned while vault lock was held (err=%v)", err)
	case <-time.After(150 * time.Millisecond):
		// Expected: ClearVault is waiting for the lock.
	}
	close(release)
	if err := <-lockDone; err != nil {
		t.Fatalf("lock holder failed: %v", err)
	}
	if err := <-clearDone; err != nil {
		t.Fatalf("ClearVault failed after lock release: %v", err)
	}

	vault, err := config.ReadVault()
	if err != nil {
		t.Fatalf("ReadVault after ClearVault: %v", err)
	}
	if vault["@auth/state"] != "keep-me" {
		t.Fatalf("reserved entry lost: %+v", vault)
	}
	if _, ok := vault["user.key"]; ok {
		t.Fatalf("user.key should have been cleared")
	}

	// Verify RotateMasterKey also waits for the vault lock.
	locked2 := make(chan struct{})
	release2 := make(chan struct{})
	lockDone2 := make(chan error, 1)
	go func() {
		lockDone2 <- config.WithVaultLock(func() error {
			close(locked2)
			<-release2
			return nil
		})
	}()
	<-locked2

	rotDone := make(chan error, 1)
	go func() {
		_, err := config.RotateMasterKey(false)
		rotDone <- err
	}()

	select {
	case err := <-rotDone:
		close(release2)
		t.Fatalf("RotateMasterKey returned while vault lock was held (err=%v)", err)
	case <-time.After(150 * time.Millisecond):
		// Expected: RotateMasterKey is waiting for the lock.
	}
	close(release2)
	if err := <-lockDone2; err != nil {
		t.Fatalf("second lock holder failed: %v", err)
	}
	if err := <-rotDone; err != nil {
		t.Fatalf("RotateMasterKey failed after lock release: %v", err)
	}
	vault, err = config.ReadVault()
	if err != nil || vault["@auth/state"] != "keep-me" {
		t.Fatalf("vault unreadable after locked rotate: %v %+v", err, vault)
	}
}
