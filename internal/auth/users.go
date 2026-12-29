// Web users, sessions and the first-run setup code.
//
// Passwords are hashed with argon2id in the PHC encoding the Bun kit
// writes ($argon2id$v=19$m=65536,t=2,p=1$...), so a user created by one
// kit logs in on the other. A session is a signed cookie value
// <payload>.<hmac> whose payload carries the username, the expiry and a
// fingerprint of the password hash, so changing a password ends every
// open session of that user.
package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"golang.org/x/crypto/argon2"
)

// Session lifetime: 12 hours.
const SessionSeconds = 12 * 3600

// PasswordMin is the minimum password length.
const PasswordMin = 10

// GeneratedPasswordLength is the default length of a generated password.
const GeneratedPasswordLength = 24

const passwordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

const (
	argonMemory  = 65536
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 32
)

// HashPassword hashes password with argon2id and returns the PHC string
// the Bun kit writes.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	enc := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		argonMemory, argonTime, argonThreads, enc(salt), enc(key)), nil
}

// VerifyPassword checks password against a PHC argon2id hash. Any parse
// failure or mismatch returns false.
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false
	}
	if parts[2] != "v=19" {
		return false
	}
	params := map[string]uint64{}
	for _, kv := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			return false
		}
		n, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return false
		}
		params[pair[0]] = n
	}
	mem, okM := params["m"]
	tm, okT := params["t"]
	th, okP := params["p"]
	if !okM || !okT || !okP || th > 255 || tm == 0 || mem == 0 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		salt, err = base64.StdEncoding.DecodeString(parts[4])
		if err != nil {
			return false
		}
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		want, err = base64.StdEncoding.DecodeString(parts[5])
		if err != nil {
			return false
		}
	}
	if len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, uint32(tm), uint32(mem), uint8(th), uint32(len(want)))
	return SafeEqual(base64.RawStdEncoding.EncodeToString(got), base64.RawStdEncoding.EncodeToString(want))
}

var (
	dummyOnce sync.Once
	dummyHash string
)

func dummyPasswordHash() string {
	dummyOnce.Do(func() {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		h, err := HashPassword(hex.EncodeToString(b))
		if err == nil {
			dummyHash = h
		}
	})
	return dummyHash
}

// GeneratePassword returns an unbiased random password without ambiguous
// characters. Without an argument it has GeneratedPasswordLength chars.
func GeneratePassword(length ...int) (string, error) {
	n := GeneratedPasswordLength
	if len(length) > 0 {
		n = length[0]
	}
	if n < 0 {
		n = 0
	}
	var sb strings.Builder
	max := big.NewInt(int64(len(passwordAlphabet)))
	for i := 0; i < n; i++ {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(passwordAlphabet[v.Int64()])
	}
	return sb.String(), nil
}

// IsValidUsername reports whether username is 2 to 32 lower-case letters,
// digits, dot, hyphen or underscore.
func IsValidUsername(username string) bool { return usernamePattern.MatchString(username) }

func checkPasswordValue(password string) error {
	if len([]rune(password)) < PasswordMin {
		return app.ErrUsage(fmt.Sprintf("The password needs at least %d characters.", PasswordMin))
	}
	if len([]rune(password)) > 256 {
		return app.ErrUsage("The password can have at most 256 characters.")
	}
	return nil
}

func userInfo(u StoredUser) UserInfo {
	return UserInfo{Username: u.Username, CreatedAt: u.CreatedAt, LastLoginAt: u.LastLoginAt}
}

// ListUsers lists web users without password hashes.
func ListUsers() ([]UserInfo, error) {
	state, err := LoadAuth()
	if err != nil {
		return nil, err
	}
	out := make([]UserInfo, len(state.Users))
	for i, u := range state.Users {
		out[i] = userInfo(u)
	}
	if out == nil {
		out = []UserInfo{}
	}
	return out, nil
}

// CheckNewUser validates the username and password of a new account, so the
// setup form can refuse them before spending the one-time code.
func CheckNewUser(username, password string) error {
	if !IsValidUsername(strings.ToLower(strings.TrimSpace(username))) {
		return app.ErrUsage("Use 2 to 32 lower-case letters, digits, dot, hyphen or underscore for the username.")
	}
	return checkPasswordValue(password)
}

// ErrAlreadySetUp is returned by CreateFirstUser when a user already exists.
var ErrAlreadySetUp = errors.New("server already has a user")

// CreateFirstUser atomically creates the first web user under the vault lock.
// If another user already exists, it returns ErrAlreadySetUp without writing.
func CreateFirstUser(username, password string) (UserInfo, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	if err := CheckNewUser(name, password); err != nil {
		return UserInfo{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return UserInfo{}, err
	}
	var created UserInfo
	err = MutateAuth(func(state *AuthState) (bool, error) {
		if len(state.Users) > 0 {
			return false, ErrAlreadySetUp
		}
		user := StoredUser{Username: name, PasswordHash: hash, CreatedAt: NowISO(), LastLoginAt: nil}
		state.Users = append(state.Users, user)
		created = userInfo(user)
		return true, nil
	})
	if err != nil {
		return UserInfo{}, err
	}
	return created, nil
}

// CreateUser creates a web user and fails when the username is taken.
func CreateUser(username, password string) (UserInfo, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	if err := CheckNewUser(name, password); err != nil {
		return UserInfo{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return UserInfo{}, err
	}
	var created UserInfo
	err = MutateAuth(func(state *AuthState) (bool, error) {
		for _, u := range state.Users {
			if u.Username == name {
				return false, app.ErrUsage(fmt.Sprintf("User %q already exists. Change the password with: server user set %s", name, name))
			}
		}
		user := StoredUser{Username: name, PasswordHash: hash, CreatedAt: NowISO(), LastLoginAt: nil}
		state.Users = append(state.Users, user)
		created = userInfo(user)
		return true, nil
	})
	if err != nil {
		return UserInfo{}, err
	}
	return created, nil
}

// SetPassword changes the password of an existing user, ending its sessions.
func SetPassword(username, password string) error {
	name := strings.ToLower(strings.TrimSpace(username))
	if err := checkPasswordValue(password); err != nil {
		return err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return MutateAuth(func(state *AuthState) (bool, error) {
		for i := range state.Users {
			if state.Users[i].Username == name {
				state.Users[i].PasswordHash = hash
				return true, nil
			}
		}
		return false, app.ErrNotFound(fmt.Sprintf("User %q does not exist.", name))
	})
}

// RemoveUser removes a user and reports whether it existed.
func RemoveUser(username string) (bool, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	removed := false
	err := MutateAuth(func(state *AuthState) (bool, error) {
		before := len(state.Users)
		// Build a fresh slice so the cached state is never mutated in place.
		next := make([]StoredUser, 0, len(state.Users))
		for _, u := range state.Users {
			if u.Username != name {
				next = append(next, u)
			}
		}
		state.Users = next
		removed = len(state.Users) != before
		if removed {
			// Connections approved by this user end with the account.
			grants := make([]StoredGrant, 0, len(state.Grants))
			for _, g := range state.Grants {
				if g.Username != name {
					grants = append(grants, g)
				}
			}
			state.Grants = grants
		}
		return removed, nil
	})
	return removed, err
}

// VerifyLogin checks a username and password, recording the login time on
// success. Unknown users spend comparable time so the answer does not
// reveal which usernames exist.
func VerifyLogin(username, password string) (bool, error) {
	name := strings.ToLower(strings.TrimSpace(username))
	state, err := LoadAuth()
	if err != nil {
		return false, err
	}
	var found *StoredUser
	for i := range state.Users {
		if state.Users[i].Username == name {
			found = &state.Users[i]
			break
		}
	}
	if found == nil {
		_ = VerifyPassword(password, dummyPasswordHash())
		return false, nil
	}
	ok := VerifyPassword(password, found.PasswordHash)
	if ok {
		now := NowISO()
		_ = MutateAuth(func(s *AuthState) (bool, error) {
			for i := range s.Users {
				if s.Users[i].Username == name {
					s.Users[i].LastLoginAt = &now
					return true, nil
				}
			}
			return false, nil
		})
	}
	return ok, nil
}

func fingerprint(user StoredUser) string {
	h := SHA256Hex(user.PasswordHash)
	if len(h) > 16 {
		return h[:16]
	}
	return h
}

type sessionPayload struct {
	U string `json:"u"`
	E int64  `json:"e"`
	P string `json:"p"`
}

// CreateSession creates the signed cookie value of a session for username.
func CreateSession(username string) (string, error) {
	state, err := LoadAuth()
	if err != nil {
		return "", err
	}
	var user *StoredUser
	for i := range state.Users {
		if state.Users[i].Username == username {
			user = &state.Users[i]
			break
		}
	}
	if user == nil {
		return "", app.ErrNotFound(fmt.Sprintf("User %q does not exist.", username))
	}
	exp := time.Now().Unix() + SessionSeconds
	payloadJSON, err := json.Marshal(sessionPayload{U: user.Username, E: exp, P: fingerprint(*user)})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadJSON)
	key, err := SessionKey()
	if err != nil {
		return "", err
	}
	return payload + "." + HMACSHA256(key, payload), nil
}

// ReadSession returns the username of a valid session cookie value, or "".
func ReadSession(cookie string) (string, error) {
	parts := strings.Split(cookie, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", nil
	}
	payload, signature := parts[0], parts[1]
	state, err := LoadAuth()
	if err != nil {
		return "", err
	}
	if state.Keys == nil || state.Keys.Session == "" {
		return "", nil
	}
	if !SafeEqual(HMACSHA256(state.Keys.Session, payload), signature) {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(payload)
		if err != nil {
			return "", nil
		}
	}
	var data sessionPayload
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", nil
	}
	if data.U == "" || float64(data.E) < float64(time.Now().Unix()) {
		return "", nil
	}
	for _, u := range state.Users {
		if u.Username == data.U {
			if data.P != fingerprint(u) {
				return "", nil
			}
			return u.Username, nil
		}
	}
	return "", nil
}

var (
	setupMu   sync.Mutex
	setupCode string
)

// SetupCode returns the one-time setup code of this process, valid while
// no user exists.
func SetupCode() (string, error) {
	setupMu.Lock()
	defer setupMu.Unlock()
	if setupCode != "" {
		return setupCode, nil
	}
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, v := range b {
		sb.WriteByte(alphabet[int(v)%len(alphabet)])
	}
	setupCode = sb.String()
	return setupCode, nil
}

// ConsumeSetupCode consumes the setup code: true once, for the right code,
// while no user exists. Holding setupMu across the check and clear prevents
// two concurrent setup requests from both consuming the same code.
func ConsumeSetupCode(code string) (bool, error) {
	setupMu.Lock()
	defer setupMu.Unlock()
	if setupCode == "" {
		return false, nil
	}
	state, err := LoadAuth()
	if err != nil {
		return false, err
	}
	if len(state.Users) > 0 {
		setupCode = ""
		return false, nil
	}
	cleaned := strings.ToUpper(strings.TrimSpace(code))
	var kept []rune
	for _, r := range cleaned {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			kept = append(kept, r)
		}
	}
	ok := SafeEqual(string(kept), setupCode)
	if ok {
		setupCode = ""
	}
	return ok, nil
}

// ResetSetupCode clears the in-memory setup code. It exists for tests.
func ResetSetupCode() {
	setupMu.Lock()
	setupCode = ""
	setupMu.Unlock()
}
