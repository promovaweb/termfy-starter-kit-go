// Request authentication for /api/v1: web session cookie (every scope, with
// CSRF guard on writes) or API token (Authorization: Bearer). OAuth access
// tokens are accepted on /mcp only and refused here with 403.
package server

import (
	"fmt"
	"net/http"
	"regexp"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
)

var nonCookieAlnumRe = regexp.MustCompile(`[^a-zA-Z0-9]`)

// SessionCookieName returns `<bin>_session`, matching the Bun starter kit.
func SessionCookieName() string {
	return nonCookieAlnumRe.ReplaceAllString(app.GetManifest().Bin, "_") + "_session"
}

// SessionUser returns the username carried by a valid session cookie, if any.
func SessionUser(r *http.Request) (string, bool) {
	val, ok := ReadCookies(r)[SessionCookieName()]
	if !ok || val == "" {
		return "", false
	}
	user, err := auth.ReadSession(val)
	if err != nil || user == "" {
		return "", false
	}
	return user, true
}

// PrincipalOf resolves the authenticated caller of an /api/v1 request, or nil
// when anonymous. Invalid bearer headers return 401; OAuth tokens return 403.
func PrincipalOf(r *http.Request, ctx *Context) (*auth.Principal, error) {
	if authValues, hasAuth := r.Header["Authorization"]; hasAuth {
		if len(authValues) > 1 {
			SetAuthFailure(r, auth.ReasonMalformed)
			return nil, &HTTPError{
				Status:  http.StatusUnauthorized,
				Code:    "unauthenticated",
				Message: "The bearer token is invalid, expired or revoked.",
			}
		}
		headerVal := r.Header.Get("Authorization")
		res, err := auth.CheckBearer(&headerVal, ctx.MCPURL())
		if err != nil {
			return nil, err
		}
		if res.Principal == nil {
			SetAuthFailure(r, res.Reason)
			return nil, &HTTPError{
				Status:  http.StatusUnauthorized,
				Code:    "unauthenticated",
				Message: "The bearer token is invalid, expired or revoked.",
			}
		}
		if res.Principal.Kind == auth.PrincipalOAuth {
			return nil, &HTTPError{
				Status:  http.StatusForbidden,
				Code:    "forbidden",
				Message: "OAuth tokens are accepted on /mcp only. Use an API token for /api/v1.",
			}
		}
		return res.Principal, nil
	}
	if user, ok := SessionUser(r); ok {
		return &auth.Principal{
			Kind:    auth.PrincipalSession,
			Subject: user,
			Label:   user,
			Scopes:  append([]auth.Scope(nil), auth.Scopes...),
		}, nil
	}
	return nil, nil
}

// RequireScope ensures the caller holds scope. Browser session writes must
// pass the same-origin CSRF check.
func RequireScope(r *http.Request, ctx *Context, scope auth.Scope) (*auth.Principal, error) {
	principal, err := PrincipalOf(r, ctx)
	if err != nil {
		return nil, err
	}
	if principal == nil {
		SetAuthFailure(r, auth.ReasonMissing)
		return nil, &HTTPError{
			Status:  http.StatusUnauthorized,
			Code:    "unauthenticated",
			Message: "Log in or send an API token.",
		}
	}
	if !auth.HasScope(principal, scope) {
		return nil, &HTTPError{
			Status:  http.StatusForbidden,
			Code:    "forbidden",
			Message: fmt.Sprintf("This action needs the %q scope.", scope),
		}
	}
	if principal.Kind == auth.PrincipalSession && r.Method != http.MethodGet && r.Method != http.MethodHead {
		if err := AssertSameOrigin(r, ctx); err != nil {
			return nil, err
		}
	}
	return principal, nil
}
