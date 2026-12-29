// Connectivity checks for ChatGPT and claude.ai (`server connect`).
//
// Verifies the public URL configuration, HTTPS, port 443, /healthz, RFC 9728
// protected resource metadata, RFC 8414 authorization server metadata and the
// unauthenticated 401 challenge on POST /mcp. Never follows redirects, enforces
// a 5-second timeout per request and never prints secrets.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// ConnectCheckStatus is the outcome of a single connectivity check.
type ConnectCheckStatus string

// Check statuses.
const (
	ConnectOK      ConnectCheckStatus = "ok"
	ConnectWarn    ConnectCheckStatus = "warn"
	ConnectFail    ConnectCheckStatus = "fail"
	ConnectSkipped ConnectCheckStatus = "skipped"
)

// ConnectCheck is one diagnostic check produced by CheckServerConnect.
type ConnectCheck struct {
	Name   string             `json:"name"`
	Status ConnectCheckStatus `json:"status"`
	Detail string             `json:"detail"`
	Fix    string             `json:"fix,omitempty"`
}

// ConnectReport is the full report returned by CheckServerConnect and `server connect --json`.
type ConnectReport struct {
	OK        bool           `json:"ok"`
	PublicURL *string        `json:"publicUrl"`
	MCPURL    *string        `json:"mcpUrl"`
	Checks    []ConnectCheck `json:"checks"`
	Steps     []string       `json:"steps"`
}

// ConnectDoer executes an HTTP request (injectable for offline tests).
type ConnectDoer func(req *http.Request) (*http.Response, error)

// ConnectOptions configures CheckServerConnect.
type ConnectOptions struct {
	PublicURL    string
	HasPublicURL bool
	Do           ConnectDoer
	Timeout      time.Duration
}

const defaultConnectTimeout = 5 * time.Second

func isRedirectStatus(status int) bool {
	return status >= 300 && status < 400
}

func connectErrorMessage(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "request timed out"
	}
	return err.Error()
}

var resourceMetadataRe = regexp.MustCompile(`(?i)resource_metadata="?([^",\s]+)"?`)

// CheckServerConnect runs all `server connect` checks in order without
// following redirects.
func CheckServerConnect(ctx context.Context, opts ConnectOptions) (ConnectReport, error) {
	m := app.GetManifest()
	settings, err := config.ReadSettings()
	if err != nil {
		return ConnectReport{}, err
	}
	configured := strings.TrimSpace(settingString(settings, "server.public_url", ""))
	if opts.HasPublicURL {
		configured = strings.TrimSpace(opts.PublicURL)
	}
	localPort := settingInt(settings, "server.port", config.DefaultServerPort())
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultConnectTimeout
	}

	do := opts.Do
	if do == nil {
		client := &http.Client{
			Timeout: timeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		do = client.Do
	}

	probe := func(method, target string, headers map[string]string, body []byte) (*http.Response, error) {
		reqCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		var reader *bytes.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		} else {
			reader = bytes.NewReader(nil)
		}
		req, err := http.NewRequestWithContext(reqCtx, method, target, reader)
		if err != nil {
			return nil, err
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := do(req)
		if err != nil {
			return nil, err
		}
		// The body is read here because the deadline ends with this function.
		defer res.Body.Close()
		data, err := io.ReadAll(io.LimitReader(res.Body, MaxRequestBodyBytes))
		if err != nil {
			return nil, err
		}
		res.Body = io.NopCloser(bytes.NewReader(data))
		return res, nil
	}

	checks := make([]ConnectCheck, 0, 7)
	add := func(name string, status ConnectCheckStatus, detail, fix string) {
		checks = append(checks, ConnectCheck{Name: name, Status: status, Detail: detail, Fix: fix})
	}
	skipRemaining := func(reason string) {
		names := []string{"https", "port-443", "healthz", "resource-metadata", "oauth-metadata", "mcp-challenge"}
		for _, name := range names {
			seen := false
			for _, c := range checks {
				if c.Name == name {
					seen = true
					break
				}
			}
			if !seen {
				add(name, ConnectSkipped, reason, "")
			}
		}
	}

	// 1. Public URL configured
	if configured == "" {
		add("public-url", ConnectFail, "server.public_url is not configured.",
			fmt.Sprintf("Set it with %q.", m.Bin+" config set server.public_url https://your-host.example"))
		skipRemaining("Skipped because server.public_url is not configured.")
		return ConnectReport{
			OK:        false,
			PublicURL: nil,
			MCPURL:    nil,
			Checks:    checks,
			Steps: []string{
				fmt.Sprintf("Expose %q over HTTPS (for example: tailscale funnel --bg --https=443 http://127.0.0.1:%d).", m.Bin+" serve", localPort),
				fmt.Sprintf("Save the public URL: %s config set server.public_url https://your-host.example", m.Bin),
				fmt.Sprintf("Run %q again to verify.", m.Bin+" server connect"),
			},
		}, nil
	}

	publicURL, err := config.NormalizePublicURL(configured)
	if err != nil {
		add("public-url", ConnectFail, err.Error(),
			fmt.Sprintf("Set a valid HTTPS URL with %q.", m.Bin+" config set server.public_url https://your-host.example"))
		skipRemaining("Skipped because server.public_url is invalid.")
		return ConnectReport{
			OK:        false,
			PublicURL: nil,
			MCPURL:    nil,
			Checks:    checks,
			Steps: []string{
				fmt.Sprintf("Fix the URL with %q.", m.Bin+" config set server.public_url https://your-host.example"),
				fmt.Sprintf("Run %q again.", m.Bin+" server connect"),
			},
		}, nil
	}
	parsed, _ := url.Parse(publicURL)
	mcpURL := auth.MCPResource(publicURL)
	add("public-url", ConnectOK, publicURL, "")

	// 2. HTTPS
	if parsed.Scheme == "https" {
		add("https", ConnectOK, "Uses HTTPS.", "")
	} else {
		add("https", ConnectFail,
			fmt.Sprintf("Uses %s; ChatGPT and claude.ai require HTTPS.", parsed.Scheme),
			fmt.Sprintf("Expose the server over HTTPS and run %q.", m.Bin+" config set server.public_url https://..."))
	}

	// 3. Port 443
	effectivePort := parsed.Port()
	if effectivePort == "" {
		if parsed.Scheme == "https" {
			effectivePort = "443"
		} else {
			effectivePort = "80"
		}
	}
	if effectivePort == "443" {
		add("port-443", ConnectOK, "Port 443.", "")
	} else {
		add("port-443", ConnectWarn,
			fmt.Sprintf("Uses port %s; port 443 is recommended for ChatGPT and claude.ai.", effectivePort),
			fmt.Sprintf("Expose the server on HTTPS port 443 (for example: tailscale funnel --bg --https=443 http://127.0.0.1:%d).", localPort))
	}

	// 4. /healthz responds with this binary's name
	healthOK := false
	res, err := probe(http.MethodGet, publicURL+"/healthz", nil, nil)
	if err != nil {
		add("healthz", ConnectFail,
			fmt.Sprintf("Could not reach %s/healthz: %s.", publicURL, connectErrorMessage(err)),
			fmt.Sprintf("Start %q and verify the tunnel or proxy reaches it.", m.Bin+" serve"))
	} else {
		defer res.Body.Close()
		if isRedirectStatus(res.StatusCode) {
			add("healthz", ConnectFail,
				fmt.Sprintf("/healthz redirected (HTTP %d); redirects are not followed.", res.StatusCode),
				"Point server.public_url to the final HTTPS URL without redirects.")
		} else if res.StatusCode < 200 || res.StatusCode >= 300 {
			add("healthz", ConnectFail,
				fmt.Sprintf("/healthz answered HTTP %d.", res.StatusCode),
				fmt.Sprintf("Make sure %q is running and forwarded at %s.", m.Bin+" serve", publicURL))
		} else {
			var body struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			}
			_ = json.NewDecoder(res.Body).Decode(&body)
			if body.Name == m.Bin {
				healthOK = true
				detail := m.Bin
				if body.Version != "" {
					detail += " v" + body.Version
				}
				add("healthz", ConnectOK, detail+" answered at /healthz.", "")
			} else {
				got := body.Name
				if got == "" {
					got = "unknown"
				}
				add("healthz", ConnectFail,
					fmt.Sprintf("/healthz answered for %q instead of %q.", got, m.Bin),
					fmt.Sprintf("Check that %s forwards to this %q instance.", publicURL, m.Bin+" serve"))
			}
		}
	}

	if !healthOK {
		skipRemaining("Skipped because /healthz did not succeed.")
		return ConnectReport{
			OK:        false,
			PublicURL: &publicURL,
			MCPURL:    &mcpURL,
			Checks:    checks,
			Steps: []string{
				fmt.Sprintf("Start the server with %q and confirm the HTTPS tunnel reaches it.", m.Bin+" serve"),
				fmt.Sprintf("Run %q again.", m.Bin+" server connect"),
			},
		}, nil
	}

	// 5. Protected resource metadata (RFC 9728)
	if res, err := probe(http.MethodGet, publicURL+"/.well-known/oauth-protected-resource/mcp", nil, nil); err != nil {
		add("resource-metadata", ConnectFail,
			fmt.Sprintf("Could not fetch protected resource metadata: %s.", connectErrorMessage(err)),
			fmt.Sprintf("Check that %s/.well-known/oauth-protected-resource/mcp is reachable.", publicURL))
	} else {
		defer res.Body.Close()
		if isRedirectStatus(res.StatusCode) {
			add("resource-metadata", ConnectFail,
				fmt.Sprintf("Protected resource metadata redirected (HTTP %d).", res.StatusCode),
				"Forward /.well-known/oauth-protected-resource/mcp without redirects.")
		} else if res.StatusCode < 200 || res.StatusCode >= 300 {
			add("resource-metadata", ConnectFail,
				fmt.Sprintf("/.well-known/oauth-protected-resource/mcp answered HTTP %d.", res.StatusCode),
				"Forward /.well-known/* to the server without authentication.")
		} else {
			var body struct {
				Resource string `json:"resource"`
			}
			_ = json.NewDecoder(res.Body).Decode(&body)
			if body.Resource == mcpURL {
				add("resource-metadata", ConnectOK, fmt.Sprintf("resource matches %s.", mcpURL), "")
			} else {
				got := body.Resource
				if got == "" {
					got = "missing"
				}
				add("resource-metadata", ConnectFail,
					fmt.Sprintf("Expected resource %q, got %q.", mcpURL, got),
					fmt.Sprintf("Set server.public_url to %q and restart %q.", publicURL, m.Bin+" serve"))
			}
		}
	}

	// 6. Authorization server metadata (RFC 8414)
	if res, err := probe(http.MethodGet, publicURL+"/.well-known/oauth-authorization-server", nil, nil); err != nil {
		add("oauth-metadata", ConnectFail,
			fmt.Sprintf("Could not fetch OAuth metadata: %s.", connectErrorMessage(err)),
			fmt.Sprintf("Check that %s/.well-known/oauth-authorization-server is reachable.", publicURL))
	} else {
		defer res.Body.Close()
		if isRedirectStatus(res.StatusCode) {
			add("oauth-metadata", ConnectFail,
				fmt.Sprintf("OAuth metadata redirected (HTTP %d).", res.StatusCode),
				"Forward /.well-known/oauth-authorization-server without redirects.")
		} else if res.StatusCode < 200 || res.StatusCode >= 300 {
			add("oauth-metadata", ConnectFail,
				fmt.Sprintf("/.well-known/oauth-authorization-server answered HTTP %d.", res.StatusCode),
				"Forward /.well-known/* to the server without authentication.")
		} else {
			var body struct {
				Issuer                        string   `json:"issuer"`
				CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
				RegistrationEndpoint          string   `json:"registration_endpoint"`
			}
			_ = json.NewDecoder(res.Body).Decode(&body)
			var problems []string
			if body.Issuer != publicURL {
				got := body.Issuer
				if got == "" {
					got = "missing"
				}
				problems = append(problems, fmt.Sprintf("issuer is %q (expected %q)", got, publicURL))
			}
			hasS256 := false
			for _, m := range body.CodeChallengeMethodsSupported {
				if m == "S256" {
					hasS256 = true
					break
				}
			}
			if !hasS256 {
				problems = append(problems, "PKCE S256 is missing")
			}
			if body.RegistrationEndpoint == "" {
				problems = append(problems, "registration_endpoint is missing")
			}
			if len(problems) > 0 {
				add("oauth-metadata", ConnectFail,
					strings.Join(problems, "; "),
					fmt.Sprintf("Set server.public_url to %q and restart %q.", publicURL, m.Bin+" serve"))
			} else {
				add("oauth-metadata", ConnectOK, fmt.Sprintf("issuer %s, PKCE S256, client registration enabled.", publicURL), "")
			}
		}
	}

	// 7. POST /mcp without token answers 401 with resource_metadata
	initPayload := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if res, err := probe(http.MethodPost, mcpURL, map[string]string{
		"Content-Type": "application/json",
		"Accept":       "application/json, text/event-stream",
	}, initPayload); err != nil {
		add("mcp-challenge", ConnectFail,
			fmt.Sprintf("Could not reach %s: %s.", mcpURL, connectErrorMessage(err)),
			fmt.Sprintf("Check that %s accepts POST requests through the proxy.", mcpURL))
	} else {
		defer res.Body.Close()
		if isRedirectStatus(res.StatusCode) {
			add("mcp-challenge", ConnectFail,
				fmt.Sprintf("POST /mcp redirected (HTTP %d).", res.StatusCode),
				"Forward POST /mcp directly without redirects.")
		} else if res.StatusCode != http.StatusUnauthorized {
			add("mcp-challenge", ConnectFail,
				fmt.Sprintf("POST /mcp without a token returned HTTP %d instead of 401.", res.StatusCode),
				"Ensure the proxy forwards POST /mcp and preserves 401 responses.")
		} else {
			wwwAuth := res.Header.Get("WWW-Authenticate")
			expected := publicURL + "/.well-known/oauth-protected-resource/mcp"
			match := resourceMetadataRe.FindStringSubmatch(wwwAuth)
			if match != nil && match[1] == expected {
				add("mcp-challenge", ConnectOK, "401 with WWW-Authenticate resource_metadata.", "")
			} else if match != nil {
				add("mcp-challenge", ConnectFail,
					fmt.Sprintf("401 on POST /mcp points resource_metadata to %q (expected %q).", match[1], expected),
					fmt.Sprintf("Set server.public_url to %q, restart %q and keep the proxy from rewriting WWW-Authenticate.", publicURL, m.Bin+" serve"))
			} else {
				add("mcp-challenge", ConnectFail,
					"401 on POST /mcp is missing resource_metadata in WWW-Authenticate.",
					"Ensure the proxy preserves the WWW-Authenticate header on 401 responses.")
			}
		}
	}

	ok := true
	for _, c := range checks {
		if c.Status == ConnectFail {
			ok = false
			break
		}
	}
	return ConnectReport{
		OK:        ok,
		PublicURL: &publicURL,
		MCPURL:    &mcpURL,
		Checks:    checks,
		Steps: []string{
			fmt.Sprintf("In ChatGPT or claude.ai, add a custom MCP connector with URL: %s", mcpURL),
			"Choose OAuth authentication (no API key to paste).",
			"Sign in with your web user and approve the requested scopes.",
		},
	}, nil
}
