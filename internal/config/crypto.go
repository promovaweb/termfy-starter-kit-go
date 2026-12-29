// AES-256-GCM encryption and master key management for credentials.json.
//
// Algorithm: AES-256-GCM with a random 12-byte IV and a 16-byte auth tag.
// The 32-byte master key comes, in order, from:
//  1. the <BIN>_MASTER_KEY environment variable (64 hex characters);
//  2. ~/.<bin>/master.key, generated on first write with mode 0600.
package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

const (
	vaultAlgorithm = "aes-256-gcm"
	keySize        = 32
	ivSize         = 12
	tagSize        = 16
)

var hexKeyPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// EncryptedEnvelope is the on-disk JSON structure of credentials.json.
type EncryptedEnvelope struct {
	Version   int    `json:"version"`
	Algorithm string `json:"algorithm"`
	IV        string `json:"iv"`
	Tag       string `json:"tag"`
	Data      string `json:"data"`
}

// MasterKeySource identifies where the active master key comes from.
type MasterKeySource string

// Possible master key sources.
const (
	MasterKeyEnv  MasterKeySource = "env"
	MasterKeyFile MasterKeySource = "file"
	MasterKeyNone MasterKeySource = "none"
)

// GetMasterKeySource reports where the master key would come from without creating files.
func GetMasterKeySource() MasterKeySource {
	if os.Getenv(MasterKeyVariable()) != "" {
		return MasterKeyEnv
	}
	if Exists(MasterKeyPath()) {
		return MasterKeyFile
	}
	return MasterKeyNone
}

// KeyFromEnv reads and validates the optional environment master key without file fallback.
func KeyFromEnv() ([]byte, error) {
	value := os.Getenv(MasterKeyVariable())
	if value == "" {
		return nil, nil
	}
	clean := strings.TrimSpace(value)
	if !hexKeyPattern.MatchString(clean) {
		return nil, app.ErrCredentials(
			fmt.Sprintf("%s must have 64 hexadecimal characters (32 bytes). Generate one with: openssl rand -hex 32", MasterKeyVariable()),
		)
	}
	key, err := hex.DecodeString(clean)
	if err != nil {
		return nil, app.ErrCredentials(
			fmt.Sprintf("%s must have 64 hexadecimal characters (32 bytes). Generate one with: openssl rand -hex 32", MasterKeyVariable()),
		)
	}
	return key, nil
}

// GetMasterKey reads the 32-byte master key.
// When createIfMissing is true, generates master.key (0600) if neither the
// environment variable nor the file exists. When ignoreEnvironment is true,
// reads only from master.key on disk.
func GetMasterKey(createIfMissing, ignoreEnvironment bool) ([]byte, error) {
	if !ignoreEnvironment {
		fromEnv, err := KeyFromEnv()
		if err != nil {
			return nil, err
		}
		if fromEnv != nil {
			return fromEnv, nil
		}
	}

	path := MasterKeyPath()
	if Exists(path) {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to read %s", path))
		}
		content := strings.TrimSpace(string(raw))
		if !hexKeyPattern.MatchString(content) {
			return nil, app.ErrCredentials(fmt.Sprintf("%s is corrupted: expected 64 hexadecimal characters.", path))
		}
		key, err := hex.DecodeString(content)
		if err != nil {
			return nil, app.ErrCredentials(fmt.Sprintf("%s is corrupted: expected 64 hexadecimal characters.", path))
		}
		return key, nil
	}

	if !createIfMissing {
		return nil, app.ErrCredentials(
			fmt.Sprintf("No master key found. Set %s or save a credential to generate %s.", MasterKeyVariable(), path),
		)
	}

	if _, err := EnsureBaseDir(); err != nil {
		return nil, err
	}
	fresh := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, fresh); err != nil {
		return nil, app.ErrCredentials(fmt.Sprintf("Failed to generate master key: %s", err.Error()))
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(fresh)+"\n"), 0o600); err != nil {
		return nil, app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, app.ClassifyFSError(err, app.ExitCredentials, fmt.Sprintf("Failed to write %s", path))
	}
	return fresh, nil
}

// Encrypt encrypts plaintext using AES-256-GCM and returns a serializable envelope.
func Encrypt(plaintext string, key []byte) (EncryptedEnvelope, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return EncryptedEnvelope{}, app.ErrCredentials(fmt.Sprintf("Invalid master key: %s", err.Error()))
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EncryptedEnvelope{}, app.ErrCredentials(fmt.Sprintf("Failed to initialize cipher: %s", err.Error()))
	}
	iv := make([]byte, ivSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return EncryptedEnvelope{}, app.ErrCredentials(fmt.Sprintf("Failed to generate IV: %s", err.Error()))
	}
	sealed := gcm.Seal(nil, iv, []byte(plaintext), nil)
	overhead := gcm.Overhead()
	ciphertext := sealed[:len(sealed)-overhead]
	tag := sealed[len(sealed)-overhead:]
	return EncryptedEnvelope{
		Version:   1,
		Algorithm: vaultAlgorithm,
		IV:        base64.StdEncoding.EncodeToString(iv),
		Tag:       base64.StdEncoding.EncodeToString(tag),
		Data:      base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

// Decrypt decrypts an EncryptedEnvelope using the provided 32-byte key.
func Decrypt(envelope EncryptedEnvelope, key []byte) (string, error) {
	if envelope.Version != 1 || envelope.Algorithm != vaultAlgorithm {
		return "", app.ErrCredentials(fmt.Sprintf("Unrecognized credentials.json format (version %d).", envelope.Version))
	}
	iv, err := base64.StdEncoding.DecodeString(envelope.IV)
	if err != nil || len(iv) != ivSize {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	tag, err := base64.StdEncoding.DecodeString(envelope.Tag)
	if err != nil || len(tag) != tagSize {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(envelope.Data)
	if err != nil {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	combined := make([]byte, 0, len(ciphertext)+len(tag))
	combined = append(combined, ciphertext...)
	combined = append(combined, tag...)
	plaintext, err := gcm.Open(nil, iv, combined, nil)
	if err != nil {
		return "", app.ErrCredentials("Could not decrypt credentials.json. The master key changed or the file was altered.")
	}
	return string(plaintext), nil
}

// IsValidEnvelope reports whether a decoded JSON map has the expected envelope shape.
func IsValidEnvelope(v map[string]any) bool {
	if v == nil {
		return false
	}
	ver, ok := v["version"].(float64)
	if !ok || ver != 1 {
		return false
	}
	alg, ok := v["algorithm"].(string)
	if !ok || alg != vaultAlgorithm {
		return false
	}
	for _, field := range []string{"iv", "tag", "data"} {
		if _, ok := v[field].(string); !ok {
			return false
		}
	}
	return true
}
