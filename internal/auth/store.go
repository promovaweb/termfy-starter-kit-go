// Authentication state kept in the encrypted vault.
//
// Every collection is one reserved vault entry, JSON-encoded:
//
//   - @auth/users          web users (argon2id password hashes)
//   - @auth/tokens         API tokens (SHA-256 hashes)
//   - @auth/oauth-clients  OAuth clients registered or seen by CIMD
//   - @auth/oauth-grants   OAuth grants with hashed refresh and access tokens
//   - @auth/keys           random keys (session signing)
//
// Reads are cached by the vault file modification time and size, so a
// running serve sees tokens created by the CLI without a restart. Writes
// hold the cross-process vault lock through config.WithVaultLock.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// AuthPrefix prefixes every authentication entry in the vault.
const AuthPrefix = "@auth/"

// Entry names inside the vault.
const (
	entryUsers   = AuthPrefix + "users"
	entryTokens  = AuthPrefix + "tokens"
	entryClients = AuthPrefix + "oauth-clients"
	entryGrants  = AuthPrefix + "oauth-grants"
	entryKeys    = AuthPrefix + "keys"
)

// StoredUser is a web user as stored.
type StoredUser struct {
	Username     string  `json:"username"`
	PasswordHash string  `json:"passwordHash"`
	CreatedAt    string  `json:"createdAt"`
	LastLoginAt  *string `json:"lastLoginAt"`
}

// StoredToken is an API token as stored (never the plain value).
type StoredToken struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	Hash       string  `json:"hash"`
	Scopes     []Scope `json:"scopes"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt"`
	ExpiresAt  *string `json:"expiresAt"`
}

// StoredClient is an OAuth client registered by RFC 7591 or seen by CIMD.
type StoredClient struct {
	ClientID     string   `json:"clientId"`
	Name         string   `json:"name"`
	Registration string   `json:"registration"`
	RedirectURIs []string `json:"redirectUris"`
	CreatedAt    string   `json:"createdAt"`
	LastUsedAt   *string  `json:"lastUsedAt"`
}

// StoredAccess is a hashed access token of a grant.
type StoredAccess struct {
	Hash      string `json:"hash"`
	ExpiresAt string `json:"expiresAt"`
}

// StoredGrant is one authorization of a client by a web user.
type StoredGrant struct {
	ID                   string         `json:"id"`
	ClientID             string         `json:"clientId"`
	Username             string         `json:"username"`
	Scopes               []Scope        `json:"scopes"`
	Resource             string         `json:"resource"`
	RefreshHash          string         `json:"refreshHash"`
	RetiredRefreshHashes []string       `json:"retiredRefreshHashes"`
	Access               []StoredAccess `json:"access"`
	CreatedAt            string         `json:"createdAt"`
	LastUsedAt           string         `json:"lastUsedAt"`
	ExpiresAt            string         `json:"expiresAt"`
}

// StoredKeys holds the random keys owned by the auth layer.
type StoredKeys struct {
	Session string `json:"session"`
}

// AuthState is the whole authentication state.
type AuthState struct {
	Users   []StoredUser
	Tokens  []StoredToken
	Clients []StoredClient
	Grants  []StoredGrant
	Keys    *StoredKeys
}

func parseEntry[T any](vault config.Vault, name string, fallback T) T {
	raw, ok := vault[name]
	if !ok {
		return fallback
	}
	var out T
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return fallback
	}
	return out
}

func stateFromVault(vault config.Vault) AuthState {
	users := parseEntry(vault, entryUsers, []StoredUser{})
	tokens := parseEntry(vault, entryTokens, []StoredToken{})
	clients := parseEntry(vault, entryClients, []StoredClient{})
	grants := parseEntry(vault, entryGrants, []StoredGrant{})
	if users == nil {
		users = []StoredUser{}
	}
	if tokens == nil {
		tokens = []StoredToken{}
	}
	if clients == nil {
		clients = []StoredClient{}
	}
	if grants == nil {
		grants = []StoredGrant{}
	}
	return AuthState{
		Users:   users,
		Tokens:  tokens,
		Clients: clients,
		Grants:  grants,
		Keys:    parseEntry[*StoredKeys](vault, entryKeys, nil),
	}
}

func marshalCompact(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func stateIntoVault(vault config.Vault, state *AuthState) error {
	pairs := []struct {
		name  string
		value any
	}{
		{entryUsers, state.Users},
		{entryTokens, state.Tokens},
		{entryClients, state.Clients},
		{entryGrants, state.Grants},
	}
	for _, p := range pairs {
		s, err := marshalCompact(p.value)
		if err != nil {
			return err
		}
		vault[p.name] = s
	}
	if state.Keys != nil {
		s, err := marshalCompact(state.Keys)
		if err != nil {
			return err
		}
		vault[entryKeys] = s
	}
	return nil
}

var (
	cacheMu    sync.Mutex
	cacheStamp string
	cacheState *AuthState
)

func vaultStamp() string {
	path := config.CredentialsPath()
	info, err := os.Stat(path)
	if err != nil {
		return path + ":none"
	}
	return path + ":" + info.ModTime().Format(time.RFC3339Nano) + ":" + itoa(info.Size())
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func cloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneState(s AuthState) AuthState {
	out := AuthState{Keys: nil}
	if s.Keys != nil {
		k := *s.Keys
		out.Keys = &k
	}
	out.Users = make([]StoredUser, len(s.Users))
	for i, u := range s.Users {
		out.Users[i] = u
		if u.LastLoginAt != nil {
			v := *u.LastLoginAt
			out.Users[i].LastLoginAt = &v
		}
	}
	out.Tokens = make([]StoredToken, len(s.Tokens))
	for i, t := range s.Tokens {
		out.Tokens[i] = t
		out.Tokens[i].Scopes = append([]Scope(nil), t.Scopes...)
		if t.LastUsedAt != nil {
			v := *t.LastUsedAt
			out.Tokens[i].LastUsedAt = &v
		}
		if t.ExpiresAt != nil {
			v := *t.ExpiresAt
			out.Tokens[i].ExpiresAt = &v
		}
	}
	out.Clients = make([]StoredClient, len(s.Clients))
	for i, c := range s.Clients {
		out.Clients[i] = c
		out.Clients[i].RedirectURIs = cloneStrings(c.RedirectURIs)
		if c.LastUsedAt != nil {
			v := *c.LastUsedAt
			out.Clients[i].LastUsedAt = &v
		}
	}
	out.Grants = make([]StoredGrant, len(s.Grants))
	for i, g := range s.Grants {
		out.Grants[i] = g
		out.Grants[i].Scopes = append([]Scope(nil), g.Scopes...)
		out.Grants[i].RetiredRefreshHashes = cloneStrings(g.RetiredRefreshHashes)
		out.Grants[i].Access = append([]StoredAccess(nil), g.Access...)
	}
	return out
}

// LoadAuth reads the authentication state, cached while the vault file is
// unchanged.
func LoadAuth() (AuthState, error) {
	stamp := vaultStamp()
	cacheMu.Lock()
	if cacheState != nil && cacheStamp == stamp {
		st := cloneState(*cacheState)
		cacheMu.Unlock()
		return st, nil
	}
	cacheMu.Unlock()
	var state AuthState
	if config.Exists(config.CredentialsPath()) {
		vault, err := config.ReadVault()
		if err != nil {
			return AuthState{}, err
		}
		state = stateFromVault(vault)
	} else {
		state = stateFromVault(config.Vault{})
	}
	cacheMu.Lock()
	cp := cloneState(state)
	cacheState = &cp
	cacheStamp = stamp
	cacheMu.Unlock()
	return cloneState(state), nil
}

// MutateAuth changes the authentication state under the vault lock. The
// mutator returns write=false to skip the write. The write happens even
// when the mutator returns an error with write=true, so a revocation can
// persist and still report its error to the caller.
func MutateAuth(mutator func(state *AuthState) (bool, error)) error {
	var mutErr error
	err := config.WithVaultLock(func() error {
		vault := config.Vault{}
		if config.Exists(config.CredentialsPath()) {
			v, readErr := config.ReadVault()
			if readErr != nil {
				return readErr
			}
			vault = v
		}
		state := stateFromVault(vault)
		write, mErr := mutator(&state)
		mutErr = mErr
		if !write {
			return nil
		}
		if convErr := stateIntoVault(vault, &state); convErr != nil {
			return convErr
		}
		_, writeErr := config.WriteVault(vault)
		return writeErr
	})
	cacheMu.Lock()
	cacheState = nil
	cacheStamp = ""
	cacheMu.Unlock()
	if err != nil {
		return err
	}
	return mutErr
}

// ClearAuth removes every @auth/ entry, keeping user credentials.
func ClearAuth() error {
	err := config.WithVaultLock(func() error {
		path := config.CredentialsPath()
		if !config.Exists(path) {
			return nil
		}
		vault, readErr := config.ReadVault()
		if readErr != nil {
			return readErr
		}
		changed := false
		for name := range vault {
			if strings.HasPrefix(name, AuthPrefix) {
				delete(vault, name)
				changed = true
			}
		}
		if !changed {
			return nil
		}
		_, writeErr := config.WriteVault(vault)
		return writeErr
	})
	cacheMu.Lock()
	cacheState = nil
	cacheStamp = ""
	cacheMu.Unlock()
	return err
}

// SessionKey returns the session signing key, creating it on first use.
func SessionKey() (string, error) {
	state, err := LoadAuth()
	if err != nil {
		return "", err
	}
	if state.Keys != nil && state.Keys.Session != "" {
		return state.Keys.Session, nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	fresh := hex.EncodeToString(b)
	if err := MutateAuth(func(s *AuthState) (bool, error) {
		if s.Keys == nil {
			s.Keys = &StoredKeys{Session: fresh}
			return true, nil
		}
		if s.Keys.Session == "" {
			s.Keys.Session = fresh
			return true, nil
		}
		fresh = s.Keys.Session
		return false, nil
	}); err != nil {
		return "", err
	}
	return fresh, nil
}

// NowISO returns the current time as an ISO string with millisecond
// precision in UTC, matching Date#toISOString.
func NowISO() string { return FormatISO(time.Now()) }

// FormatISO formats t the way JavaScript Date#toISOString does.
func FormatISO(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000") + "Z"
}

// ParseISO parses an ISO timestamp, returning the zero time on failure.
func ParseISO(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	return time.Time{}
}
