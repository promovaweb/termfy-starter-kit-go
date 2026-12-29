// Encrypted credentials vault in credentials.json.
//
// The vault stores an EncryptedEnvelope whose decrypted JSON payload is a
// flat { "name": "value" } map with keys sorted deterministically. Names
// starting with "@" are reserved for internal binary state: user-facing
// listing hides them and ClearVault preserves them.
//
// Writes are atomic (temporary file and rename, mode 0600) and serialized
// across processes by a lock file (5 s wait, 15 s stale timeout).
package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// Vault maps credential identifiers to secret values.
type Vault map[string]string

// ReservedPrefix marks internal vault entries hidden from user listing.
const ReservedPrefix = "@"

const (
	lockTimeout = 5 * time.Second
	lockStale   = 15 * time.Second
	lockPoll    = 10 * time.Millisecond
)

var (
	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)
	renameFile  = os.Rename
)

// IsReserved reports whether a vault entry name is reserved for internal use.
func IsReserved(name string) bool {
	return strings.HasPrefix(name, ReservedPrefix)
}

// WithVaultLock runs fn while holding the exclusive credentials.json.lock file.
// Waits up to 5 seconds; a lock older than 15 seconds is treated as stale and removed.
func WithVaultLock(fn func() error) error {
	if _, err := EnsureBaseDir(); err != nil {
		return err
	}
	lockPath := CredentialsPath() + ".lock"
	deadline := time.Now().Add(lockTimeout)
	var lockFile *os.File

	for lockFile == nil {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			lockFile = f
			break
		}
		if !errors.Is(err, os.ErrExist) && !errors.Is(err, syscall.EEXIST) {
			return app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to lock %s", lockPath))
		}
		if info, statErr := os.Stat(lockPath); statErr == nil {
			if time.Since(info.ModTime()) > lockStale {
				_ = os.Remove(lockPath)
			}
		}
		if time.Now().After(deadline) {
			return app.ErrCredentials(fmt.Sprintf("The vault is locked by another process (%s).", lockPath))
		}
		time.Sleep(lockPoll)
	}

	defer func() {
		_ = lockFile.Close()
		_ = os.Remove(lockPath)
	}()

	return fn()
}

// UpdateVault reads, mutates and writes the vault under the lock.
// If mutator returns (false, nil), the write is skipped.
func UpdateVault(mutator func(vault Vault) (bool, error)) error {
	return WithVaultLock(func() error {
		vault := Vault{}
		if Exists(CredentialsPath()) {
			var err error
			vault, err = ReadVault()
			if err != nil {
				return err
			}
		}
		changed, err := mutator(vault)
		if err != nil || !changed {
			return err
		}
		_, err = WriteVault(vault)
		return err
	})
}

// ValidateName normalizes and validates a credential identifier.
func ValidateName(name string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(name))
	if !namePattern.MatchString(clean) {
		return "", app.ErrUsage(
			fmt.Sprintf("Invalid credential name: %q. Use lower-case letters, digits, dot, hyphen or underscore (up to 64 characters).", name),
			map[string]any{"name": name},
		)
	}
	return clean, nil
}

// ReadVault reads and decrypts credentials.json. A missing file yields an empty vault.
func ReadVault(keyOverride ...[]byte) (Vault, error) {
	path := CredentialsPath()
	if !Exists(path) {
		return Vault{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to read %s", path))
	}
	var rawMap map[string]any
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, app.ErrCredentials(fmt.Sprintf("%s does not contain valid JSON.", path), map[string]any{"path": path})
	}
	if !IsValidEnvelope(rawMap) {
		return nil, app.ErrCredentials(fmt.Sprintf("%s is not in the expected encrypted format.", path), map[string]any{"path": path})
	}
	var env EncryptedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, app.ErrCredentials(fmt.Sprintf("%s is not in the expected encrypted format.", path), map[string]any{"path": path})
	}

	var key []byte
	if len(keyOverride) > 0 && keyOverride[0] != nil {
		key = keyOverride[0]
	} else {
		key, err = GetMasterKey(false, false)
		if err != nil {
			return nil, err
		}
	}

	plaintext, err := Decrypt(env, key)
	if err != nil {
		return nil, err
	}

	var decoded any
	if err := json.Unmarshal([]byte(plaintext), &decoded); err != nil {
		return nil, app.ErrCredentials("The decrypted content of credentials.json is not valid JSON.")
	}
	obj, ok := decoded.(map[string]any)
	if !ok {
		return nil, app.ErrCredentials("The decrypted content of credentials.json must be an object.")
	}
	vault := make(Vault, len(obj))
	for k, v := range obj {
		str, ok := v.(string)
		if !ok {
			return nil, app.ErrCredentials("The decrypted content of credentials.json must be an object.")
		}
		vault[k] = str
	}
	return vault, nil
}

func marshalCompact(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func marshalIndented(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteVault encrypts and writes the whole vault atomically with mode 0600,
// creating master.key if needed.
func WriteVault(vault Vault) (string, error) {
	if _, err := EnsureBaseDir(); err != nil {
		return "", err
	}
	key, err := GetMasterKey(true, false)
	if err != nil {
		return "", err
	}
	if vault == nil {
		vault = Vault{}
	}
	payload, err := marshalCompact(vault)
	if err != nil {
		return "", app.ErrCredentials(fmt.Sprintf("Failed to serialize vault: %s", err.Error()))
	}
	env, err := Encrypt(payload, key)
	if err != nil {
		return "", err
	}
	encoded, err := marshalIndented(env)
	if err != nil {
		return "", app.ErrCredentials(fmt.Sprintf("Failed to serialize envelope: %s", err.Error()))
	}
	path := CredentialsPath()
	tmpFile, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.tmp")
	if err != nil {
		return "", app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	tmp := tmpFile.Name()
	if _, err := tmpFile.Write(encoded); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	_ = os.Chmod(tmp, 0o600)
	if err := renameFile(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	return path, nil
}

// SetCredential saves or replaces a credential in the vault.
func SetCredential(name, value string) error {
	key, err := ValidateName(name)
	if err != nil {
		return err
	}
	if len(value) == 0 {
		return app.ErrUsage("The credential value cannot be empty.", map[string]any{"name": key})
	}
	return UpdateVault(func(vault Vault) (bool, error) {
		vault[key] = value
		return true, nil
	})
}

// GetCredential reads a credential value, returning ExitCredentials when absent.
func GetCredential(name string) (string, error) {
	key, err := ValidateName(name)
	if err != nil {
		return "", err
	}
	vault, err := ReadVault()
	if err != nil {
		return "", err
	}
	value, ok := vault[key]
	if !ok {
		return "", app.ErrCredentials(
			fmt.Sprintf("Credential %q not found. Save it with: %s credentials set %s", key, app.GetManifest().Bin, key),
			map[string]any{"name": key},
		)
	}
	return value, nil
}

// RemoveCredential deletes a credential from the vault. Returns false if absent.
func RemoveCredential(name string) (bool, error) {
	key, err := ValidateName(name)
	if err != nil {
		return false, err
	}
	removed := false
	err = UpdateVault(func(vault Vault) (bool, error) {
		if _, ok := vault[key]; !ok {
			return false, nil
		}
		delete(vault, key)
		removed = true
		return true, nil
	})
	return removed, err
}

// ListCredentials returns non-reserved credential names in alphabetical order.
func ListCredentials() ([]string, error) {
	vault, err := ReadVault()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(vault))
	for name := range vault {
		if !IsReserved(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// ClearVault removes all user credentials while preserving reserved @ entries.
// When no reserved entries remain, credentials.json is deleted. Keeps master.key.
func ClearVault() (bool, error) {
	path := CredentialsPath()
	if !Exists(path) {
		return false, nil
	}
	cleared := false
	err := WithVaultLock(func() error {
		if !Exists(path) {
			return nil
		}
		vault, readErr := ReadVault()
		if readErr == nil {
			reserved := Vault{}
			for name, value := range vault {
				if IsReserved(name) {
					reserved[name] = value
				}
			}
			if len(reserved) > 0 {
				if _, err := WriteVault(reserved); err != nil {
					return err
				}
				cleared = true
				return nil
			}
		}
		// Either no reserved entries remained or the vault was unreadable: remove the file under the lock.
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to remove %s", path))
		}
		cleared = true
		return nil
	})
	return cleared, err
}

// Mask obscures a secret for display, keeping the first 4 and last 2 runes.
func Mask(value string) string {
	runes := []rune(value)
	if len(runes) <= 8 {
		return strings.Repeat("*", len(runes))
	}
	stars := len(runes) - 6
	if stars > 12 {
		stars = 12
	}
	return string(runes[:4]) + strings.Repeat("*", stars) + string(runes[len(runes)-2:])
}

// VaultStatusInfo summarizes the vault without exposing secret values.
type VaultStatusInfo struct {
	File            string          `json:"file"`
	Exists          bool            `json:"exists"`
	MasterKeySource MasterKeySource `json:"masterKeySource"`
	Count           int             `json:"count"`
	Names           []string        `json:"names"`
}

// VaultStatus returns a summary of the vault for `credentials status` and MCP.
func VaultStatus() VaultStatusInfo {
	file := CredentialsPath()
	present := Exists(file)
	source := GetMasterKeySource()
	names := []string{}
	if present && source != MasterKeyNone {
		if listed, err := ListCredentials(); err == nil {
			names = listed
		}
	}
	return VaultStatusInfo{
		File:            file,
		Exists:          present,
		MasterKeySource: source,
		Count:           len(names),
		Names:           names,
	}
}

// RotateResult is returned by RotateMasterKey.
type RotateResult struct {
	Rotated bool   `json:"rotated"`
	Source  string `json:"source"`
}

// RotateMasterKey re-encrypts the vault with a new master key and writes
// master.key with mode 0600. With fromEnv=true, master.key decrypts the vault
// and <BIN>_MASTER_KEY supplies the new key.
func RotateMasterKey(fromEnv bool) (RotateResult, error) {
	var result RotateResult
	err := WithVaultLock(func() error {
		if !Exists(CredentialsPath()) {
			return app.ErrCredentials("No credentials vault found.")
		}
		current, err := GetMasterKey(false, fromEnv)
		if err != nil {
			return err
		}
		vault, err := ReadVault(current)
		if err != nil {
			return err
		}

		var fresh []byte
		if fromEnv {
			fresh, err = KeyFromEnv()
			if err != nil {
				return err
			}
			if fresh == nil {
				return app.ErrCredentials(fmt.Sprintf("%s must supply the new master key.", MasterKeyVariable()))
			}
		} else {
			fresh = make([]byte, keySize)
			if _, err := io.ReadFull(rand.Reader, fresh); err != nil {
				return app.ErrCredentials(fmt.Sprintf("Failed to generate master key: %s", err.Error()))
			}
		}

		payload, err := marshalCompact(vault)
		if err != nil {
			return app.ErrCredentials("Could not rotate the master key; the vault was not changed.")
		}
		env, err := Encrypt(payload, fresh)
		if err != nil {
			return app.ErrCredentials("Could not rotate the master key; the vault was not changed.")
		}
		encodedVault, err := marshalIndented(env)
		if err != nil {
			return app.ErrCredentials("Could not rotate the master key; the vault was not changed.")
		}

		keyPath := MasterKeyPath()
		var previous []byte
		hasPrevious := false
		if Exists(keyPath) {
			previous, err = os.ReadFile(keyPath)
			if err != nil {
				return app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to read %s", keyPath))
			}
			hasPrevious = true
		}

		staging, err := os.MkdirTemp(BaseDir(), ".rotate-")
		if err != nil {
			return app.ErrCredentials("Could not rotate the master key; the vault was not changed.")
		}
		retainBackup := false
		defer func() {
			if !retainBackup {
				_ = os.RemoveAll(staging)
			}
		}()

		replaced := false
		stageErr := func() error {
			if err := os.Chmod(staging, 0o700); err != nil {
				return err
			}
			if hasPrevious {
				prevPath := filepath.Join(staging, "previous.key")
				if err := os.WriteFile(prevPath, previous, 0o600); err != nil {
					return err
				}
				_ = os.Chmod(prevPath, 0o600)
			}
			stagedKey := filepath.Join(staging, "master.key")
			stagedVault := filepath.Join(staging, "credentials.json")
			if err := os.WriteFile(stagedKey, []byte(hex.EncodeToString(fresh)+"\n"), 0o600); err != nil {
				return err
			}
			_ = os.Chmod(stagedKey, 0o600)
			if err := os.WriteFile(stagedVault, encodedVault, 0o600); err != nil {
				return err
			}
			_ = os.Chmod(stagedVault, 0o600)
			if err := renameFile(stagedKey, keyPath); err != nil {
				return err
			}
			replaced = true
			if err := renameFile(stagedVault, CredentialsPath()); err != nil {
				return err
			}
			return nil
		}()

		if stageErr != nil {
			if replaced {
				var rollbackErr error
				if hasPrevious {
					rollbackErr = renameFile(filepath.Join(staging, "previous.key"), keyPath)
				} else {
					rollbackErr = os.Remove(keyPath)
				}
				if rollbackErr != nil {
					retainBackup = true
					hint := "Remove the replacement master.key and keep the original environment key"
					if hasPrevious {
						hint = "Restore previous.key as master.key"
					}
					return app.ErrCredentials(
						fmt.Sprintf("Key rollback failed. Recovery files remain in %s. %s before using the vault.", staging, hint),
					)
				}
			}
			return app.ErrCredentials("Could not rotate the master key; the vault was not changed.")
		}

		if !fromEnv {
			_ = os.Unsetenv(MasterKeyVariable())
		}
		source := "file"
		if fromEnv {
			source = "env"
		}
		result = RotateResult{Rotated: true, Source: source}
		return nil
	})
	return result, err
}
