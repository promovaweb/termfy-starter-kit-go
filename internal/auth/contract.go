// Shared authentication types of the web mode.
//
// Every piece of authentication state (web users, API tokens, OAuth clients,
// grants and keys) lives in the encrypted vault under the reserved @auth/
// namespace. Nothing here is ever logged, returned by an MCP tool, printed
// in a TUI frame or sent to the web app, except where a type says so
// explicitly (the plain API token, returned once at creation).
package auth

// Scope is a permission level. Admin implies write, which implies read.
type Scope string

// Permission levels.
const (
	ScopeRead  Scope = "read"
	ScopeWrite Scope = "write"
	ScopeAdmin Scope = "admin"
)

// Scopes lists every scope from the weakest to the strongest.
var Scopes = []Scope{ScopeRead, ScopeWrite, ScopeAdmin}

// BearerFailureReason explains why a Bearer check failed (access log only).
type BearerFailureReason string

// Bearer failure reasons.
const (
	ReasonMissing       BearerFailureReason = "missing"
	ReasonMalformed     BearerFailureReason = "malformed"
	ReasonUnknown       BearerFailureReason = "unknown"
	ReasonExpired       BearerFailureReason = "expired"
	ReasonWrongResource BearerFailureReason = "wrong_resource"
)

// BearerCheckResult is the outcome of CheckBearer.
type BearerCheckResult struct {
	Principal *Principal
	Reason    BearerFailureReason
}

// PrincipalKind tells how a request proved who it is.
type PrincipalKind string

// Principal kinds.
const (
	PrincipalSession  PrincipalKind = "session"
	PrincipalAPIToken PrincipalKind = "api-token"
	PrincipalOAuth    PrincipalKind = "oauth"
)

// Principal is the authenticated caller of one request.
type Principal struct {
	Kind     PrincipalKind `json:"kind"`
	Subject  string        `json:"subject"`
	Label    string        `json:"label"`
	Scopes   []Scope       `json:"scopes"`
	Resource string        `json:"resource,omitempty"`
}

// UserInfo is the public view of a web user (never the password hash).
type UserInfo struct {
	Username    string  `json:"username"`
	CreatedAt   string  `json:"createdAt"`
	LastLoginAt *string `json:"lastLoginAt"`
}

// ApiTokenInfo is the public view of an API token.
type ApiTokenInfo struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	Scopes     []Scope `json:"scopes"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt"`
	ExpiresAt  *string `json:"expiresAt"`
}

// CreatedApiToken is returned once, when the plain token exists.
type CreatedApiToken struct {
	Token string       `json:"token"`
	Info  ApiTokenInfo `json:"info"`
}

// RotatedApiToken is a created token plus the id it replaced.
type RotatedApiToken struct {
	Token    string       `json:"token"`
	Info     ApiTokenInfo `json:"info"`
	Replaced string       `json:"replaced"`
}

// OAuthClientInfo is the public view of an OAuth client and its grant.
type OAuthClientInfo struct {
	ClientID     string   `json:"clientId"`
	Name         string   `json:"name"`
	Registration string   `json:"registration"`
	RedirectURIs []string `json:"redirectUris"`
	Scopes       []Scope  `json:"scopes"`
	CreatedAt    string   `json:"createdAt"`
	LastUsedAt   *string  `json:"lastUsedAt"`
	Connected    bool     `json:"connected"`
}

// AuthSummary counts users, tokens and OAuth clients without secrets.
type AuthSummary struct {
	NeedsSetup       bool `json:"needsSetup"`
	Users            int  `json:"users"`
	APITokens        int  `json:"apiTokens"`
	OAuthClients     int  `json:"oauthClients"`
	ConnectedClients int  `json:"connectedClients"`
}

// HasScope reports whether the principal holds the needed scope.
func HasScope(p *Principal, needed Scope) bool {
	if p == nil {
		return false
	}
	rank := map[Scope]int{ScopeRead: 0, ScopeWrite: 1, ScopeAdmin: 2}
	for _, s := range p.Scopes {
		if rank[s] >= rank[needed] {
			return true
		}
	}
	return false
}

// AuthSummaryOf counts the authentication state without secrets.
func AuthSummaryOf() (AuthSummary, error) {
	state, err := LoadAuth()
	if err != nil {
		return AuthSummary{}, err
	}
	clients, err := ListOAuthClients()
	if err != nil {
		return AuthSummary{}, err
	}
	connected := 0
	for _, c := range clients {
		if c.Connected {
			connected++
		}
	}
	return AuthSummary{
		NeedsSetup:       len(state.Users) == 0,
		Users:            len(state.Users),
		APITokens:        len(state.Tokens),
		OAuthClients:     len(clients),
		ConnectedClients: connected,
	}, nil
}
