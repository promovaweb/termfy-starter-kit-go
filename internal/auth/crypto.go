// Cryptographic helpers of the auth layer: random secrets, SHA-256 of
// tokens, HMAC signatures, constant-time comparison and the PKCE S256
// transform. Stored secrets are always hashes.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"regexp"
)

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// RandomBase62 returns a random string of length base62 characters with
// rejection sampling, so every character is equally likely.
func RandomBase62(length int) (string, error) {
	out := make([]byte, 0, length)
	for len(out) < length {
		buf := make([]byte, length*2)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if b < 248 {
				out = append(out, base62Alphabet[int(b)%62])
				if len(out) == length {
					break
				}
			}
		}
	}
	return string(out), nil
}

// RandomSecret returns an opaque base64url value from byteCount random bytes.
func RandomSecret(byteCount int) (string, error) {
	b := make([]byte, byteCount)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// SHA256Hex returns the SHA-256 of value in lower-case hex.
func SHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// HMACSHA256 returns HMAC-SHA256 of value under key, in base64url.
func HMACSHA256(key, value string) string {
	mac := hmac.New(sha256.New, []byte(key))
	_, _ = mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SafeEqual compares two strings in time that does not depend on where
// they differ.
func SafeEqual(a, b string) bool {
	left := []byte(a)
	right := []byte(b)
	if len(left) != len(right) {
		_ = subtle.ConstantTimeCompare(left, left)
		return false
	}
	return subtle.ConstantTimeCompare(left, right) == 1
}

// S256 returns the PKCE S256 transform: base64url(SHA-256(verifier)).
func S256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

var (
	codeVerifierPattern  = regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)
	codeChallengePattern = regexp.MustCompile(`^[A-Za-z0-9\-_]{43}$`)
)

// IsCodeVerifier reports whether value is an RFC 7636 code verifier.
func IsCodeVerifier(value string) bool { return codeVerifierPattern.MatchString(value) }

// IsCodeChallenge reports whether value is an S256 code challenge.
func IsCodeChallenge(value string) bool { return codeChallengePattern.MatchString(value) }
