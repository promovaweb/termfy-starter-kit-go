// API tokens: bearer tokens for scripts and the /api/v1 routes. The plain
// value <bin>_<32 base62> exists only in the answer of CreateApiToken; the
// vault keeps its SHA-256, a short prefix, scopes and dates. The last use
// is recorded at most once a minute per token.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

const lastUsedResolution = 60 * time.Second

func tokenPrefix() string {
	bin := strings.ToLower(app.GetManifest().Bin)
	var sb strings.Builder
	for _, r := range bin {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	if sb.Len() == 0 {
		return "termfy"
	}
	return sb.String()
}

func tokenInfo(t StoredToken) ApiTokenInfo {
	scopes := append([]Scope(nil), t.Scopes...)
	if scopes == nil {
		scopes = []Scope{}
	}
	return ApiTokenInfo{ID: t.ID, Name: t.Name, Prefix: t.Prefix, Scopes: scopes,
		CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt, ExpiresAt: t.ExpiresAt}
}

// NormalizeScopes validates a scope list: known values only, at least one.
func NormalizeScopes(scopes []string) ([]Scope, error) {
	var unknown []string
	for _, s := range scopes {
		found := false
		for _, k := range Scopes {
			if Scope(s) == k {
				found = true
				break
			}
		}
		if !found {
			unknown = append(unknown, s)
		}
	}
	if len(unknown) > 0 {
		names := make([]string, len(Scopes))
		for i, s := range Scopes {
			names[i] = string(s)
		}
		return nil, app.ErrUsage(fmt.Sprintf("Unknown scope: %s. Use %s.", strings.Join(unknown, ", "), strings.Join(names, ", ")))
	}
	seen := map[Scope]bool{}
	var unique []Scope
	for _, s := range scopes {
		sc := Scope(s)
		if !seen[sc] {
			seen[sc] = true
			unique = append(unique, sc)
		}
	}
	if len(unique) == 0 {
		names := make([]string, len(Scopes))
		for i, s := range Scopes {
			names[i] = string(s)
		}
		return nil, app.ErrUsage(fmt.Sprintf("Give at least one scope: %s.", strings.Join(names, ", ")))
	}
	return unique, nil
}

func newTokenValue() (plain, prefix string, err error) {
	rand62, err := RandomBase62(32)
	if err != nil {
		return "", "", err
	}
	plain = tokenPrefix() + "_" + rand62
	cut := len(tokenPrefix()) + 5
	if cut > len(plain) {
		cut = len(plain)
	}
	return plain, plain[:cut], nil
}

func newTokenID() (string, error) {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "tok_" + hex.EncodeToString(b), nil
}

// CreateApiToken creates an API token. The plain value is returned only here.
// expiresAt is an ISO date or "" for no expiry.
func CreateApiToken(name string, scopes []Scope, expiresAt string) (CreatedApiToken, error) {
	label := strings.TrimSpace(name)
	if label == "" || len([]rune(label)) > 80 {
		return CreatedApiToken{}, app.ErrUsage("Name the token (1 to 80 characters).")
	}
	var expPtr *string
	if expiresAt != "" {
		if !(ParseISO(expiresAt).After(time.Now())) {
			return CreatedApiToken{}, app.ErrUsage("The expiry must be a future date.")
		}
		v := expiresAt
		expPtr = &v
	}
	scopeStr := make([]string, len(scopes))
	for i, s := range scopes {
		scopeStr[i] = string(s)
	}
	normalized, err := NormalizeScopes(scopeStr)
	if err != nil {
		return CreatedApiToken{}, err
	}
	plain, prefix, err := newTokenValue()
	if err != nil {
		return CreatedApiToken{}, err
	}
	id, err := newTokenID()
	if err != nil {
		return CreatedApiToken{}, err
	}
	stored := StoredToken{ID: id, Name: label, Prefix: prefix, Hash: SHA256Hex(plain),
		Scopes: normalized, CreatedAt: NowISO(), LastUsedAt: nil, ExpiresAt: expPtr}
	if err := MutateAuth(func(state *AuthState) (bool, error) {
		state.Tokens = append(state.Tokens, stored)
		return true, nil
	}); err != nil {
		return CreatedApiToken{}, err
	}
	return CreatedApiToken{Token: plain, Info: tokenInfo(stored)}, nil
}

// ListApiTokens lists API tokens without secrets, newest first.
func ListApiTokens() ([]ApiTokenInfo, error) {
	state, err := LoadAuth()
	if err != nil {
		return nil, err
	}
	out := make([]ApiTokenInfo, len(state.Tokens))
	for i, t := range state.Tokens {
		out[i] = tokenInfo(t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	if out == nil {
		out = []ApiTokenInfo{}
	}
	return out, nil
}

// RevokeApiToken revokes an API token by id.
func RevokeApiToken(id string) (bool, error) {
	removed := false
	err := MutateAuth(func(state *AuthState) (bool, error) {
		before := len(state.Tokens)
		next := make([]StoredToken, 0, len(state.Tokens))
		for _, t := range state.Tokens {
			if t.ID != id {
				next = append(next, t)
			}
		}
		state.Tokens = next
		removed = len(state.Tokens) != before
		return removed, nil
	})
	return removed, err
}

// RotateApiToken rotates a token in a single vault write. When override is
// false the original expiry rule is kept. When override is true, expiresAt
// sets the new expiry and an empty expiresAt removes it.
func RotateApiToken(id string, expiresAt string, override bool) (RotatedApiToken, error) {
	if override && expiresAt != "" && !(ParseISO(expiresAt).After(time.Now())) {
		return RotatedApiToken{}, app.ErrUsage("The expiry must be a future date.")
	}
	plain, prefix, err := newTokenValue()
	if err != nil {
		return RotatedApiToken{}, err
	}
	newID, err := newTokenID()
	if err != nil {
		return RotatedApiToken{}, err
	}
	var rotated RotatedApiToken
	err = MutateAuth(func(state *AuthState) (bool, error) {
		idx := -1
		for i, t := range state.Tokens {
			if t.ID == id {
				idx = i
				break
			}
		}
		if idx == -1 {
			return false, app.ErrNotFound(fmt.Sprintf("Token %q does not exist.", id))
		}
		old := state.Tokens[idx]
		now := time.Now()
		var nextExpires *string
		if !override {
			if old.ExpiresAt == nil {
				nextExpires = nil
			} else {
				dur := ParseISO(*old.ExpiresAt).Sub(ParseISO(old.CreatedAt))
				if dur < time.Second {
					dur = time.Second
				}
				v := FormatISO(now.Add(dur))
				nextExpires = &v
			}
		} else if expiresAt == "" {
			nextExpires = nil
		} else {
			v := expiresAt
			nextExpires = &v
		}
		stored := StoredToken{ID: newID, Name: old.Name, Prefix: prefix, Hash: SHA256Hex(plain),
			Scopes: append([]Scope(nil), old.Scopes...), CreatedAt: FormatISO(now), LastUsedAt: nil, ExpiresAt: nextExpires}
		state.Tokens[idx] = stored
		rotated = RotatedApiToken{Token: plain, Info: tokenInfo(stored), Replaced: old.ID}
		return true, nil
	})
	if err != nil {
		return RotatedApiToken{}, err
	}
	return rotated, nil
}

// CheckApiToken checks an API token, returning the token or why it was refused.
func CheckApiToken(plain string) (*StoredToken, BearerFailureReason, error) {
	if !strings.HasPrefix(plain, tokenPrefix()+"_") {
		return nil, ReasonUnknown, nil
	}
	hash := SHA256Hex(plain)
	state, err := LoadAuth()
	if err != nil {
		return nil, ReasonUnknown, err
	}
	var found *StoredToken
	for i := range state.Tokens {
		if SafeEqual(state.Tokens[i].Hash, hash) {
			found = &state.Tokens[i]
			break
		}
	}
	if found == nil {
		return nil, ReasonUnknown, nil
	}
	if found.ExpiresAt != nil && !ParseISO(*found.ExpiresAt).After(time.Now()) {
		return nil, ReasonExpired, nil
	}
	stale := found.LastUsedAt == nil || time.Since(ParseISO(*found.LastUsedAt)) > lastUsedResolution
	if stale {
		id := found.ID
		_ = MutateAuth(func(s *AuthState) (bool, error) {
			for i := range s.Tokens {
				if s.Tokens[i].ID == id {
					now := NowISO()
					s.Tokens[i].LastUsedAt = &now
					return true, nil
				}
			}
			return false, nil
		})
	}
	cp := *found
	cp.Scopes = append([]Scope(nil), found.Scopes...)
	return &cp, "", nil
}

// MatchApiToken finds the valid token whose hash matches plain.
func MatchApiToken(plain string) (*StoredToken, error) {
	tok, _, err := CheckApiToken(plain)
	return tok, err
}
