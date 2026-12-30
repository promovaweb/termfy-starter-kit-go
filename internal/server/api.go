// Routes of the HTTP API /api/v1.
//
// Shapes and scopes match the Bun starter kit contract. Secrets never appear
// in any response, except the plain API token in the 201 response that
// creates it.
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

type apiLimiters struct {
	login *auth.RateLimiter
	setup *auth.RateLimiter
}

func newAPILimiters() *apiLimiters {
	return &apiLimiters{
		login: auth.NewRateLimiter(10, 15*time.Minute),
		setup: auth.NewRateLimiter(10, 15*time.Minute),
	}
}

// About returns the public binary identity payload for GET /api/v1/about.
func About() AboutResponse {
	m := app.GetManifest()
	links := make([]app.Link, len(m.Links))
	copy(links, m.Links)
	return AboutResponse{
		Bin:         m.Bin,
		Title:       m.Title,
		Version:     m.Version,
		Description: m.Description,
		Author:      m.Author,
		Site:        m.Site,
		Repository:  m.Repository,
		Links:       links,
		License:     m.License,
	}
}

func serverDoctor(providers mcpserver.Providers) DoctorReport {
	if providers.Doctor == nil {
		return DoctorReport{Checks: []DoctorCheck{}, OK: true}
	}
	raw, _ := providers.Doctor()
	encoded, err := json.Marshal(raw)
	if err != nil {
		return DoctorReport{Checks: []DoctorCheck{}, OK: false}
	}
	var report DoctorReport
	if err := json.Unmarshal(encoded, &report); err != nil {
		return DoctorReport{Checks: []DoctorCheck{}, OK: false}
	}
	filtered := make([]DoctorCheck, 0, len(report.Checks))
	ok := true
	for _, c := range report.Checks {
		if c.Name == "stdin" || c.Name == "stdout" {
			continue
		}
		if c.Status == "fail" {
			ok = false
		}
		filtered = append(filtered, c)
	}
	return DoctorReport{Checks: filtered, OK: ok}
}

func configEntries() ([]ConfigEntry, error) {
	settings, err := config.ReadSettings()
	if err != nil {
		return nil, err
	}
	schema := config.SettingsSchema()
	out := make([]ConfigEntry, 0, len(schema))
	for _, def := range schema {
		val, ok := config.GetPath(settings, def.Key)
		if !ok {
			val = def.Default
		}
		entry := ConfigEntry{
			Key:         def.Key,
			Type:        string(def.Type),
			Value:       val,
			Default:     def.Default,
			Description: def.Description,
		}
		if len(def.Values) > 0 {
			entry.Values = append([]string(nil), def.Values...)
		}
		out = append(out, entry)
	}
	return out, nil
}

func credentialEntries() ([]CredentialEntry, error) {
	names, err := config.ListCredentials()
	if err != nil {
		return nil, err
	}
	out := make([]CredentialEntry, 0, len(names))
	for _, name := range names {
		masked := ""
		if val, err := config.GetCredential(name); err == nil {
			masked = config.Mask(val)
		}
		out = append(out, CredentialEntry{Name: name, Masked: masked})
	}
	return out, nil
}

func sessionCookieHeader(value string, ctx *Context, maxAge int) map[string]string {
	return map[string]string{
		"Set-Cookie": SerializeCookie(SessionCookieName(), value, maxAge, ctx.IsSecure()),
	}
}

func tooManyAttempts(seconds int) *HTTPError {
	return &HTTPError{
		Status:  http.StatusTooManyRequests,
		Code:    "rate_limited",
		Message: fmt.Sprintf("Too many attempts. Try again in %d seconds.", seconds),
		Headers: map[string]string{"Retry-After": fmt.Sprintf("%d", seconds)},
	}
}

func decodeJSONObject(r *http.Request) (map[string]any, error) {
	data, err := readBodyBytes(r)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return nil, &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "Send a JSON body."}
	}
	return obj, nil
}

func requireStringField(obj map[string]any, key string, minLen, maxLen int, issues *[]ValidationIssue) string {
	raw, exists := obj[key]
	if !exists {
		*issues = append(*issues, ValidationIssue{Path: "/" + key, Message: "Required"})
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		*issues = append(*issues, ValidationIssue{Path: "/" + key, Message: "Expected string"})
		return ""
	}
	n := len([]rune(s))
	if n < minLen {
		*issues = append(*issues, ValidationIssue{Path: "/" + key, Message: fmt.Sprintf("Must contain at least %d character(s)", minLen)})
	}
	if maxLen > 0 && n > maxLen {
		*issues = append(*issues, ValidationIssue{Path: "/" + key, Message: fmt.Sprintf("Must contain at most %d character(s)", maxLen)})
	}
	return s
}

var (
	toolPathRe       = regexp.MustCompile(`^/api/v1/tools/([A-Za-z0-9_.-]+)$`)
	credentialPathRe = regexp.MustCompile(`^/api/v1/credentials/([^/]+)$`)
	tokenPathRe      = regexp.MustCompile(`^/api/v1/tokens/([A-Za-z0-9_]+)$`)
	clientPathRe     = regexp.MustCompile(`^/api/v1/oauth/clients/([^/]+)$`)
)

// HandleAPI handles /api/v1 and /api/v1/*. Returns false for other paths.
func HandleAPI(w http.ResponseWriter, r *http.Request, ctx *Context, address string, bridge *ToolBridge, providers mcpserver.Providers, limiters *apiLimiters) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") && r.URL.Path != "/api/v1" {
		return false
	}
	if err := dispatchAPI(w, r, ctx, address, bridge, providers, limiters); err != nil {
		WriteError(w, err)
	}
	return true
}

func dispatchAPI(w http.ResponseWriter, r *http.Request, ctx *Context, address string, bridge *ToolBridge, providers mcpserver.Providers, limiters *apiLimiters) error {
	path := strings.TrimRight(r.URL.Path, "/")
	method := r.Method
	route := method + " " + path

	// ------------------------------------------------------------- public
	switch route {
	case "GET /api/v1/session":
		summary, err := auth.AuthSummaryOf()
		if err != nil {
			return err
		}
		var userPtr *string
		if user, ok := SessionUser(r); ok && user != "" {
			u := user
			userPtr = &u
		}
		WriteJSON(w, http.StatusOK, SessionResponse{
			Authenticated: userPtr != nil,
			Username:      userPtr,
			NeedsSetup:    summary.NeedsSetup,
		})
		return nil

	case "POST /api/v1/session":
		if err := AssertSameOrigin(r, ctx); err != nil {
			return err
		}
		if wait := limiters.login.Hit(address); wait > 0 {
			return tooManyAttempts(wait)
		}
		obj, err := decodeJSONObject(r)
		if err != nil {
			return err
		}
		var issues []ValidationIssue
		username := requireStringField(obj, "username", 1, 64, &issues)
		password := requireStringField(obj, "password", 1, 256, &issues)
		if len(issues) > 0 {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "The request body is invalid.", Issues: issues}
		}
		ok, err := auth.VerifyLogin(username, password)
		if err != nil {
			return err
		}
		if !ok {
			return &HTTPError{Status: http.StatusUnauthorized, Code: "invalid_login", Message: "Wrong username or password."}
		}
		limiters.login.Reset(address)
		normUser := strings.ToLower(strings.TrimSpace(username))
		sess, err := auth.CreateSession(normUser)
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, SessionResponse{
			Authenticated: true,
			Username:      &normUser,
			NeedsSetup:    false,
		}, sessionCookieHeader(sess, ctx, auth.SessionSeconds))
		return nil

	case "DELETE /api/v1/session":
		if err := AssertSameOrigin(r, ctx); err != nil {
			return err
		}
		WriteNoContent(w, sessionCookieHeader("", ctx, 0))
		return nil

	case "POST /api/v1/setup":
		if err := AssertSameOrigin(r, ctx); err != nil {
			return err
		}
		summary, err := auth.AuthSummaryOf()
		if err != nil {
			return err
		}
		if !summary.NeedsSetup {
			return &HTTPError{Status: http.StatusConflict, Code: "already_set_up", Message: "The server already has a user. Log in instead."}
		}
		if wait := limiters.setup.Hit(address); wait > 0 {
			return tooManyAttempts(wait)
		}
		obj, err := decodeJSONObject(r)
		if err != nil {
			return err
		}
		var issues []ValidationIssue
		setupCode := requireStringField(obj, "setupCode", 1, 64, &issues)
		username := requireStringField(obj, "username", 1, 64, &issues)
		password := requireStringField(obj, "password", 1, 256, &issues)
		if len(issues) > 0 {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "The request body is invalid.", Issues: issues}
		}
		if err := auth.CheckNewUser(username, password); err != nil {
			return err
		}
		ok, err := auth.ConsumeSetupCode(setupCode)
		if err != nil {
			return err
		}
		if !ok {
			return &HTTPError{
				Status:  http.StatusUnauthorized,
				Code:    "invalid_setup_code",
				Message: fmt.Sprintf("Wrong setup code. It is printed by %q in the terminal.", app.GetManifest().Bin+" serve"),
			}
		}
		user, err := auth.CreateFirstUser(username, password)
		if err != nil {
			if errors.Is(err, auth.ErrAlreadySetUp) {
				return &HTTPError{Status: http.StatusConflict, Code: "already_set_up", Message: "The server already has a user. Log in instead."}
			}
			return err
		}
		sess, err := auth.CreateSession(user.Username)
		if err != nil {
			return err
		}
		u := user.Username
		WriteJSON(w, http.StatusCreated, SessionResponse{
			Authenticated: true,
			Username:      &u,
			NeedsSetup:    false,
		}, sessionCookieHeader(sess, ctx, auth.SessionSeconds))
		return nil

	case "GET /api/v1/about":
		WriteJSON(w, http.StatusOK, About())
		return nil

	case "GET /api/v1/openapi.json":
		tools, err := bridge.ListTools(r.Context())
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, OpenAPIDocument(ctx, tools))
		return nil

	// -------------------------------------------------------------- read
	case "GET /api/v1/overview":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		catalog := mcpserver.DescribeServer()
		summary, err := auth.AuthSummaryOf()
		if err != nil {
			return err
		}
		creds, err := config.ListCredentials()
		if err != nil {
			return err
		}
		snap := ctx.Snapshot()
		WriteJSON(w, http.StatusOK, OverviewResponse{
			About: About(),
			Server: OverviewServer{
				PublicURL:       snap.PublicURL,
				MCPURL:          snap.MCPURL,
				Host:            snap.Host,
				Port:            snap.Port,
				StartedAt:       snap.StartedAt,
				PublicURLLocked: snap.PublicURLLocked,
			},
			Auth:   summary,
			Doctor: serverDoctor(providers),
			Counts: OverviewCounts{
				Tools:       len(catalog.Tools),
				Resources:   len(catalog.Resources),
				Prompts:     len(catalog.Prompts),
				Settings:    len(config.SettingsSchema()),
				Credentials: len(creds),
			},
		})
		return nil

	case "GET /api/v1/doctor":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, serverDoctor(providers))
		return nil

	case "GET /api/v1/docs":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		md := ""
		if providers.SkillText != nil {
			text, err := providers.SkillText("")
			if err != nil {
				return err
			}
			md = text
		}
		WriteJSON(w, http.StatusOK, DocsResponse{Markdown: md})
		return nil

	case "GET /api/v1/cli":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		if providers.CLIDocument == nil {
			return &HTTPError{Status: http.StatusNotImplemented, Code: "not_available", Message: "The CLI document is not available in this server."}
		}
		WriteJSON(w, http.StatusOK, providers.CLIDocument())
		return nil

	case "GET /api/v1/mcp":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, mcpserver.DescribeServer())
		return nil

	case "GET /api/v1/tools":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		tools, err := bridge.ListTools(r.Context())
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, tools)
		return nil

	case "GET /api/v1/config":
		if _, err := RequireScope(r, ctx, auth.ScopeRead); err != nil {
			return err
		}
		entries, err := configEntries()
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, entries)
		return nil

	// ------------------------------------------------------------- admin
	case "PUT /api/v1/config":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		obj, err := decodeJSONObject(r)
		if err != nil {
			return err
		}
		var issues []ValidationIssue
		key := requireStringField(obj, "key", 1, 200, &issues)
		valStr := requireStringField(obj, "value", 0, 10000, &issues)
		if len(issues) > 0 {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "The request body is invalid.", Issues: issues}
		}
		if _, ok := config.DefinitionOf(key); !ok {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: fmt.Sprintf("Unknown key %q.", key)}
		}
		converted, err := config.ConvertValue(key, valStr)
		if err != nil {
			return err
		}
		settings, err := config.ReadSettings()
		if err != nil {
			return err
		}
		config.SetPath(settings, key, converted)
		if _, err := config.WriteSettings(settings); err != nil {
			return err
		}
		if key == "server.public_url" && !ctx.PublicURLLocked() {
			s, _ := converted.(string)
			_ = ctx.ApplyPublicURL(s)
		}
		entries, err := configEntries()
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Key == key {
				WriteJSON(w, http.StatusOK, e)
				return nil
			}
		}
		WriteJSON(w, http.StatusOK, nil)
		return nil

	case "GET /api/v1/credentials":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		entries, err := credentialEntries()
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, entries)
		return nil

	case "PUT /api/v1/credentials":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		obj, err := decodeJSONObject(r)
		if err != nil {
			return err
		}
		var issues []ValidationIssue
		name := requireStringField(obj, "name", 1, 64, &issues)
		val := requireStringField(obj, "value", 1, 10000, &issues)
		if len(issues) > 0 {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "The request body is invalid.", Issues: issues}
		}
		validName, err := config.ValidateName(name)
		if err != nil {
			return err
		}
		if err := config.SetCredential(validName, val); err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, CredentialEntry{Name: validName, Masked: config.Mask(val)})
		return nil

	case "GET /api/v1/tokens":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		tokens, err := auth.ListApiTokens()
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, tokens)
		return nil

	case "POST /api/v1/tokens":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		obj, err := decodeJSONObject(r)
		if err != nil {
			return err
		}
		var issues []ValidationIssue
		name := requireStringField(obj, "name", 1, 80, &issues)
		var rawScopes []string
		if raw, exists := obj["scopes"]; !exists {
			issues = append(issues, ValidationIssue{Path: "/scopes", Message: "Required"})
		} else if arr, ok := raw.([]any); !ok || len(arr) == 0 {
			issues = append(issues, ValidationIssue{Path: "/scopes", Message: "Must be a non-empty array of scopes"})
		} else {
			for i, item := range arr {
				s, ok := item.(string)
				valid := false
				if ok {
					for _, allowed := range auth.Scopes {
						if s == string(allowed) {
							valid = true
							break
						}
					}
				}
				if !valid {
					issues = append(issues, ValidationIssue{Path: fmt.Sprintf("/scopes/%d", i), Message: "Invalid scope"})
				} else {
					rawScopes = append(rawScopes, s)
				}
			}
		}
		var expiresAt string
		if raw, exists := obj["expiresAt"]; exists && raw != nil {
			s, ok := raw.(string)
			if !ok {
				issues = append(issues, ValidationIssue{Path: "/expiresAt", Message: "Expected ISO datetime string or null"})
			} else if _, err := time.Parse(time.RFC3339, s); err != nil {
				issues = append(issues, ValidationIssue{Path: "/expiresAt", Message: "Invalid ISO datetime"})
			} else {
				expiresAt = s
			}
		}
		if len(issues) > 0 {
			return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "The request body is invalid.", Issues: issues}
		}
		normalized, err := auth.NormalizeScopes(rawScopes)
		if err != nil {
			return err
		}
		created, err := auth.CreateApiToken(name, normalized, expiresAt)
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusCreated, created)
		return nil

	case "GET /api/v1/oauth/clients":
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		clients, err := auth.ListOAuthClients()
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, clients)
		return nil
	}

	// -------------------------------------------------- parameterized routes
	if m := toolPathRe.FindStringSubmatch(path); m != nil && method == http.MethodPost {
		name := m[1]
		tools, err := bridge.ListTools(r.Context())
		if err != nil {
			return err
		}
		var tool *ToolSummary
		for i := range tools {
			if tools[i].Name == name {
				tool = &tools[i]
				break
			}
		}
		if tool == nil {
			return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: fmt.Sprintf("Tool %q does not exist.", name)}
		}
		needed := auth.ScopeWrite
		if tool.ReadOnly {
			needed = auth.ScopeRead
		}
		if _, err := RequireScope(r, ctx, needed); err != nil {
			return err
		}
		bodyBytes, err := readBodyBytes(r)
		if err != nil {
			return err
		}
		args := map[string]any{}
		if strings.TrimSpace(string(bodyBytes)) != "" {
			var parsed any
			if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
				return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "Send the tool arguments as a JSON object."}
			}
			obj, ok := parsed.(map[string]any)
			if !ok || obj == nil {
				return &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "Send the tool arguments as a JSON object."}
			}
			args = obj
		}
		result, err := bridge.CallTool(r.Context(), name, args)
		if err != nil {
			return err
		}
		WriteJSON(w, http.StatusOK, result)
		return nil
	}

	if m := credentialPathRe.FindStringSubmatch(path); m != nil && method == http.MethodDelete {
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		decoded, err := url.PathUnescape(m[1])
		if err != nil {
			decoded = m[1]
		}
		removed, err := config.RemoveCredential(decoded)
		if err != nil {
			return err
		}
		if !removed {
			return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "Credential not found."}
		}
		WriteNoContent(w)
		return nil
	}

	if m := tokenPathRe.FindStringSubmatch(path); m != nil && method == http.MethodDelete {
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		removed, err := auth.RevokeApiToken(m[1])
		if err != nil {
			return err
		}
		if !removed {
			return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "Token not found."}
		}
		WriteNoContent(w)
		return nil
	}

	if m := clientPathRe.FindStringSubmatch(path); m != nil && method == http.MethodDelete {
		if _, err := RequireScope(r, ctx, auth.ScopeAdmin); err != nil {
			return err
		}
		decoded, err := url.PathUnescape(m[1])
		if err != nil {
			decoded = m[1]
		}
		removed, err := auth.RevokeOAuthClient(decoded)
		if err != nil {
			return err
		}
		if !removed {
			return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "OAuth client not found."}
		}
		WriteNoContent(w)
		return nil
	}

	return &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: fmt.Sprintf("No route for %s %s.", method, path)}
}
