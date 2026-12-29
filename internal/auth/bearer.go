// Request authentication shared by /mcp and /api/v1.
package auth

import (
	"regexp"
	"strings"
)

var bearerRe = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)

// CheckBearer checks an Authorization header against API tokens and OAuth
// access tokens issued for resource.
func CheckBearer(header *string, resource string) (BearerCheckResult, error) {
	if header == nil || strings.TrimSpace(*header) == "" {
		return BearerCheckResult{Principal: nil, Reason: ReasonMissing}, nil
	}
	m := bearerRe.FindStringSubmatch(*header)
	if m == nil {
		return BearerCheckResult{Principal: nil, Reason: ReasonMalformed}, nil
	}
	plain := m[1]
	tok, reason, err := CheckApiToken(plain)
	if err != nil {
		return BearerCheckResult{}, err
	}
	if tok != nil {
		p := Principal{Kind: PrincipalAPIToken, Subject: tok.ID, Label: tok.Name, Scopes: tok.Scopes}
		return BearerCheckResult{Principal: &p, Reason: ""}, nil
	}
	if reason == ReasonExpired {
		return BearerCheckResult{Principal: nil, Reason: ReasonExpired}, nil
	}
	return CheckAccessToken(plain, resource)
}

// AuthenticateBearer authenticates an Authorization header.
func AuthenticateBearer(header *string, resource string) (*Principal, error) {
	res, err := CheckBearer(header, resource)
	if err != nil {
		return nil, err
	}
	return res.Principal, nil
}

// ResetAuth removes every @auth/ entry from the vault.
func ResetAuth() error { return ClearAuth() }
