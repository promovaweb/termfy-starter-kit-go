// Client ID Metadata Documents (draft-ietf-oauth-client-id-metadata-document).
// A client whose client_id is an HTTPS URL is not registered: the server
// fetches the JSON document at that URL and treats it as the registration.
//
// Rules: the URL is HTTPS with a path other than /, no credentials, no
// fragment and at most 2048 characters; hosts that point inside the
// network are refused before any request, redirects are not followed, the
// request times out after 5 seconds and the body is capped at 5 KiB; the
// document client_id must equal the URL, with client_name and 1 to 10
// valid redirect_uris; documents are cached by Cache-Control max-age
// (1 minute to 24 hours, 1 hour by default), a cached document stays
// usable for 7 days when a refresh fails, failures are cached for 1
// minute and the cache holds at most 500 documents.
package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// CIMDMaxBytes is the largest document accepted, in bytes.
const CIMDMaxBytes = 5 * 1024

// CIMDTimeout is the request timeout.
const CIMDTimeout = 5000 * time.Millisecond

const (
	cimdDefaultTTL  = 3600 * time.Second
	cimdMinTTL      = 60 * time.Second
	cimdMaxTTL      = 24 * time.Hour
	cimdStale       = 7 * 24 * time.Hour
	cimdNegativeTTL = 60 * time.Second
	cimdMaxEntries  = 500
	cimdMaxRedirect = 10
)

// CIMDClient is a client described by a metadata document.
type CIMDClient struct {
	ClientID           string
	Name               string
	RedirectURIs       []string
	DeclaredAuthMethod string
	LogoURI            string
	ClientURI          string
}

// CIMDError is why a metadata document was refused. The message is safe
// to show.
type CIMDError struct{ Message string }

func (e *CIMDError) Error() string { return e.Message }

var internalPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::ffff:0:0/96"),
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

func isInternalAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	// Unmap ::ffff:a.b.c.d (in any hex or expanded form) to its IPv4 address.
	if addr.Is4In6() {
		addr = addr.Unmap()
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, p := range internalPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// isNonCanonicalIPv4 reports whether host looks like an alternative IPv4 form
// accepted by inet_aton/getaddrinfo: single decimal/hex/octal integer, or 2-4
// dot-separated numeric parts (decimal, octal with leading 0, or 0x hex).
func isNonCanonicalIPv4(host string) bool {
	parts := strings.Split(host, ".")
	if len(parts) < 1 || len(parts) > 4 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		if _, err := strconv.ParseUint(p, 0, 32); err != nil {
			return false
		}
	}
	return true
}

// IsInternalHost reports whether a host name or IP literal points inside
// the network.
func IsInternalHost(hostname string) bool {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa") {
		return true
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	// Strip an IPv6 zone identifier (%eth0 or percent-encoded %25eth0).
	if idx := strings.IndexByte(host, '%'); idx >= 0 {
		host = host[:idx]
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		// Reject any IPv4-mapped IPv6 literal unconditionally (even public IPv4)
		// to match the previous policy, plus all internal ranges.
		if addr.Is4In6() || isInternalAddr(addr) {
			return true
		}
		return false
	}
	// Reject alternative IPv4 literals (hex, octal, decimal integer, shorthand).
	if isNonCanonicalIPv4(host) {
		return true
	}
	return false
}

// IsCIMDClientID reports whether value has the shape of a metadata
// document client id (HTTPS URL with a path).
func IsCIMDClientID(value string) bool {
	if !strings.HasPrefix(value, "https://") || len(value) > 2048 {
		return false
	}
	u, err := url.Parse(value)
	if err != nil {
		return false
	}
	if strings.ToLower(u.Scheme) != "https" || u.User != nil || u.Fragment != "" || strings.Contains(value, "#") {
		return false
	}
	if u.Path == "" || u.Path == "/" {
		return false
	}
	// The URL must already be canonical: parsing and re-encoding must
	// reproduce it, which rejects dot segments and case tricks.
	return u.String() == value
}

func cimdTTL(cacheControl string) time.Duration {
	if regexp.MustCompile(`(?i)no-store|no-cache`).MatchString(cacheControl) {
		return cimdMinTTL
	}
	m := regexp.MustCompile(`(?i)max-age=(\d+)`).FindStringSubmatch(cacheControl)
	if m == nil {
		return cimdDefaultTTL
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return cimdDefaultTTL
	}
	ttl := time.Duration(n) * time.Second
	if ttl < cimdMinTTL {
		return cimdMinTTL
	}
	if ttl > cimdMaxTTL {
		return cimdMaxTTL
	}
	return ttl
}

// ParseCIMDDocument validates a parsed metadata document against its URL.
func ParseCIMDDocument(rawURL string, value any) (CIMDClient, error) {
	doc, ok := value.(map[string]any)
	if !ok {
		return CIMDClient{}, &CIMDError{Message: "The client metadata document is not a JSON object."}
	}
	if doc["client_id"] != rawURL {
		return CIMDClient{}, &CIMDError{Message: "The client_id of the metadata document does not match its URL."}
	}
	rawName, _ := doc["client_name"].(string)
	rawName = strings.TrimSpace(rawName)
	if rawName == "" {
		return CIMDClient{}, &CIMDError{Message: "The client metadata document has no client_name."}
	}
	urisRaw, ok := doc["redirect_uris"].([]any)
	if !ok || len(urisRaw) == 0 || len(urisRaw) > cimdMaxRedirect {
		return CIMDClient{}, &CIMDError{Message: "The client metadata document needs 1 to 10 valid redirect_uris."}
	}
	uris := make([]string, 0, len(urisRaw))
	for _, v := range urisRaw {
		s, ok := v.(string)
		if !ok || !ValidRedirectURI(s) {
			return CIMDClient{}, &CIMDError{Message: "The client metadata document needs 1 to 10 valid redirect_uris."}
		}
		uris = append(uris, s)
	}
	method := "none"
	if mv, present := doc["token_endpoint_auth_method"]; present {
		s, _ := mv.(string)
		method = s
	}
	if method != "none" && method != "private_key_jwt" {
		return CIMDClient{}, &CIMDError{Message: "A client metadata document must use token_endpoint_auth_method none or private_key_jwt."}
	}
	if _, present := doc["client_secret"]; present {
		return CIMDClient{}, &CIMDError{Message: "A client metadata document must not carry a client secret."}
	}
	if _, present := doc["client_secret_expires_at"]; present {
		return CIMDClient{}, &CIMDError{Message: "A client metadata document must not carry a client secret."}
	}
	if gv, present := doc["grant_types"]; present {
		arr, ok := gv.([]any)
		if !ok || !containsString(arr, "authorization_code") {
			return CIMDClient{}, &CIMDError{Message: "The client metadata document must allow the authorization_code grant."}
		}
	}
	if tv, present := doc["response_types"]; present {
		arr, ok := tv.([]any)
		if !ok || !containsString(arr, "code") {
			return CIMDClient{}, &CIMDError{Message: "The client metadata document must allow response_type code."}
		}
	}
	u, _ := url.Parse(rawURL)
	host := ""
	if u != nil {
		host = u.Host
	}
	httpsURL := func(v any) string {
		s, ok := v.(string)
		if ok && strings.HasPrefix(s, "https://") && len(s) <= 2000 {
			return s
		}
		return ""
	}
	name := rawName
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	full := fmt.Sprintf("%s (%s)", name, host)
	if len([]rune(full)) > 120 {
		full = string([]rune(full)[:120])
	}
	seen := map[string]bool{}
	uniq := make([]string, 0, len(uris))
	for _, s := range uris {
		if !seen[s] {
			seen[s] = true
			uniq = append(uniq, s)
		}
	}
	return CIMDClient{ClientID: rawURL, Name: full, RedirectURIs: uniq,
		DeclaredAuthMethod: method, LogoURI: httpsURL(doc["logo_uri"]), ClientURI: httpsURL(doc["client_uri"])}, nil
}

func containsString(arr []any, want string) bool {
	for _, v := range arr {
		if s, ok := v.(string); ok && s == want {
			return true
		}
	}
	return false
}

// CIMDResponse is one fetched metadata document.
type CIMDResponse struct {
	Status int
	Header http.Header
	Body   []byte
}

// CIMDFetch fetches a document. Injected in tests.
type CIMDFetch func(ctx context.Context, rawURL string) (CIMDResponse, error)

// CIMDLookup resolves a host name to all its addresses.
type CIMDLookup func(ctx context.Context, hostname string) ([]string, error)

type cimdEntry struct {
	client     *CIMDClient
	errMsg     string
	freshUntil time.Time
	staleUntil time.Time
}

// CIMDResolver fetches, validates and caches metadata documents.
type CIMDResolver struct {
	Fetch         CIMDFetch
	Lookup        CIMDLookup
	AllowInternal bool
	Now           func() time.Time
	mu            sync.Mutex
	cache         map[string]cimdEntry
	order         []string
}

// NewCIMDResolver builds a resolver with the system HTTP client and DNS.
func NewCIMDResolver() *CIMDResolver {
	r := &CIMDResolver{cache: map[string]cimdEntry{}}
	r.Fetch = r.defaultFetch
	r.Lookup = func(ctx context.Context, hostname string) ([]string, error) {
		addrs, err := net.DefaultResolver.LookupHost(ctx, hostname)
		return addrs, err
	}
	return r
}

func (r *CIMDResolver) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// dialer checks the address of the connection itself, so a name that changes
// its answer after the lookup still cannot reach the network behind the server.
func (r *CIMDResolver) dialer() *net.Dialer {
	return &net.Dialer{Timeout: CIMDTimeout, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if !r.AllowInternal && IsInternalHost(host) {
			return &CIMDError{Message: "The client metadata document host is not reachable from this server."}
		}
		return nil
	}}
}

func (r *CIMDResolver) defaultFetch(ctx context.Context, rawURL string) (CIMDResponse, error) {
	client := &http.Client{
		Timeout: CIMDTimeout,
		// Proxy is explicitly nil so HTTP_PROXY / HTTPS_PROXY environment
		// variables cannot route metadata document fetches into an internal proxy.
		Transport: &http.Transport{
			Proxy:             nil,
			DialContext:       r.dialer().DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return CIMDResponse{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return CIMDResponse{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	declared := resp.ContentLength
	if declared > CIMDMaxBytes {
		return CIMDResponse{}, &CIMDError{Message: "The client metadata document is larger than 5 KiB."}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, CIMDMaxBytes+1))
	if err != nil {
		return CIMDResponse{}, err
	}
	if len(body) > CIMDMaxBytes {
		return CIMDResponse{}, &CIMDError{Message: "The client metadata document is larger than 5 KiB."}
	}
	return CIMDResponse{Status: resp.StatusCode, Header: resp.Header, Body: body}, nil
}

// Clear drops cached documents.
func (r *CIMDResolver) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache = map[string]cimdEntry{}
	r.order = nil
}

func (r *CIMDResolver) storeLocked(id string, e cimdEntry) {
	if _, ok := r.cache[id]; ok {
		for i, k := range r.order {
			if k == id {
				r.order = append(r.order[:i], r.order[i+1:]...)
				break
			}
		}
	}
	r.cache[id] = e
	r.order = append(r.order, id)
	for len(r.cache) > cimdMaxEntries && len(r.order) > 0 {
		delete(r.cache, r.order[0])
		r.order = r.order[1:]
	}
}

// Resolve resolves a client id URL.
func (r *CIMDResolver) Resolve(ctx context.Context, clientID string) (CIMDClient, error) {
	if !IsCIMDClientID(clientID) {
		return CIMDClient{}, &CIMDError{Message: "client_id is not a valid client metadata document URL."}
	}
	u, _ := url.Parse(clientID)
	if !r.AllowInternal && u != nil && IsInternalHost(u.Hostname()) {
		return CIMDClient{}, &CIMDError{Message: "The client metadata document host is not reachable from this server."}
	}
	now := r.now()
	r.mu.Lock()
	cached, hasCached := r.cache[clientID]
	r.mu.Unlock()
	if hasCached && cached.freshUntil.After(now) {
		if cached.client != nil {
			return *cached.client, nil
		}
		return CIMDClient{}, &CIMDError{Message: cached.errMsg}
	}
	entry := r.load(ctx, clientID)
	if entry.client == nil && hasCached && cached.client != nil && cached.staleUntil.After(now) {
		return *cached.client, nil
	}
	r.mu.Lock()
	if r.cache == nil {
		r.cache = map[string]cimdEntry{}
	}
	r.storeLocked(clientID, entry)
	r.mu.Unlock()
	if entry.client != nil {
		return *entry.client, nil
	}
	msg := entry.errMsg
	if msg == "" {
		msg = "The client metadata document could not be read."
	}
	return CIMDClient{}, &CIMDError{Message: msg}
}

func (r *CIMDResolver) load(ctx context.Context, clientID string) cimdEntry {
	now := r.now()
	fail := func(msg string) cimdEntry {
		return cimdEntry{client: nil, errMsg: msg, freshUntil: now.Add(cimdNegativeTTL), staleUntil: now.Add(cimdNegativeTTL)}
	}
	u, _ := url.Parse(clientID)
	// DNS check runs only when Lookup is set and Fetch is the default one.
	// Callers that inject Fetch set Lookup to nil to skip it.
	if !r.AllowInternal && r.Lookup != nil && u != nil {
		addrs, err := r.Lookup(ctx, u.Hostname())
		if err != nil {
			return fail("The client metadata document host could not be resolved.")
		}
		if len(addrs) == 0 {
			return fail("The client metadata document host is not reachable from this server.")
		}
		for _, a := range addrs {
			check := a
			if strings.Contains(a, ":") {
				check = "[" + a + "]"
			}
			if IsInternalHost(check) {
				return fail("The client metadata document host is not reachable from this server.")
			}
		}
	}
	if r.Fetch == nil {
		return fail("The client metadata document could not be fetched.")
	}
	fetchCtx, cancel := context.WithTimeout(ctx, CIMDTimeout)
	defer cancel()
	resp, err := r.Fetch(fetchCtx, clientID)
	if err != nil {
		var ce *CIMDError
		if ok := asCIMDError(err, &ce); ok {
			return fail(ce.Message)
		}
		return fail("The client metadata document could not be fetched.")
	}
	if resp.Status != 200 {
		return fail(fmt.Sprintf("The client metadata document answered HTTP %d.", resp.Status))
	}
	if len(resp.Body) > CIMDMaxBytes {
		return fail("The client metadata document is larger than 5 KiB.")
	}
	var value any
	if err := json.Unmarshal(resp.Body, &value); err != nil {
		return fail("The client metadata document is not valid JSON.")
	}
	client, err := ParseCIMDDocument(clientID, value)
	if err != nil {
		if ce, ok := err.(*CIMDError); ok {
			return fail(ce.Message)
		}
		return fail("The client metadata document could not be read.")
	}
	ttl := cimdTTL(resp.Header.Get("Cache-Control"))
	stale := ttl
	if stale < cimdStale {
		stale = cimdStale
	}
	cp := client
	return cimdEntry{client: &cp, freshUntil: now.Add(ttl), staleUntil: now.Add(stale)}
}

func asCIMDError(err error, target **CIMDError) bool {
	if ce, ok := err.(*CIMDError); ok {
		*target = ce
		return true
	}
	return false
}
