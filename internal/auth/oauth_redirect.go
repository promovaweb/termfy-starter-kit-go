// Redirect URI rules of the OAuth server.
//
// Accepted at registration: HTTPS, HTTP on a loopback host (localhost,
// 127.0.0.1, [::1]) or a private app scheme; never javascript:, data:,
// file:, vbscript: or blob:, and never with a fragment. Matching at
// authorization is an exact string comparison, except loopback URIs,
// which match with any port (RFC 8252 section 7.3).
package auth

import (
	"net/url"
	"regexp"
	"strings"
)

var loopbackHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "[::1]": true}
var forbiddenSchemes = map[string]bool{"javascript:": true, "data:": true, "file:": true, "vbscript:": true, "blob:": true}
var schemePattern = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:$`)

// ValidRedirectURI checks one redirect URI.
func ValidRedirectURI(value any) bool {
	s, ok := value.(string)
	if !ok || len(s) > 2000 {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Fragment != "" || strings.Contains(s, "#") {
		return false
	}
	scheme := strings.ToLower(u.Scheme) + ":"
	if scheme == "https:" {
		return u.Hostname() != "" && u.User == nil
	}
	if scheme == "http:" {
		return u.User == nil && (loopbackHosts[u.Hostname()] || loopbackHosts["["+u.Hostname()+"]"])
	}
	// url.Parse keeps the scheme without the colon in u.Scheme.
	raw := strings.ToLower(u.Scheme) + ":"
	if forbiddenSchemes[raw] {
		return false
	}
	return schemePattern.MatchString(raw)
}

// IsLoopbackRedirect reports whether value is an http URI on loopback.
func IsLoopbackRedirect(value string) bool {
	u, err := url.Parse(value)
	if err != nil {
		return false
	}
	if strings.ToLower(u.Scheme) != "http" {
		return false
	}
	h := u.Hostname()
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

// MatchRedirectURI matches a presented URI against the registered ones.
func MatchRedirectURI(registered []string, presented string) bool {
	for _, r := range registered {
		if r == presented {
			return true
		}
	}
	if strings.Contains(presented, "#") {
		return false
	}
	p, err := url.Parse(presented)
	if err != nil {
		return false
	}
	if strings.ToLower(p.Scheme) != "http" {
		return false
	}
	h := p.Hostname()
	if !(h == "localhost" || h == "127.0.0.1" || h == "::1") {
		return false
	}
	if p.Fragment != "" || p.User != nil {
		return false
	}
	for _, r := range registered {
		u, err := url.Parse(r)
		if err != nil {
			continue
		}
		if strings.ToLower(u.Scheme) == "http" && u.Hostname() == h && u.Path == p.Path && u.RawQuery == p.RawQuery {
			return true
		}
	}
	return false
}
