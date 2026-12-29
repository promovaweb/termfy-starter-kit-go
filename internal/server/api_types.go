// Package server implements the HTTP server of the fourth mode (`serve`),
// exposing the embedded web app, the `/api/v1` HTTP API, OpenAPI 3.1,
// stateless Streamable HTTP MCP at `/mcp` and the OAuth 2.1 routes.
//
// JSON shapes of the HTTP API (`/api/v1`) match the Bun starter kit contract.
package server

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
)

// ValidationIssue describes a single invalid field in a request body.
type ValidationIssue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// APIErrorDetail is the inner object of APIErrorBody.
type APIErrorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Issues  []ValidationIssue `json:"issues,omitempty"`
}

// APIErrorBody is the error envelope returned by every non-2xx API response.
type APIErrorBody struct {
	Error APIErrorDetail `json:"error"`
}

// SessionResponse is returned by GET/POST /api/v1/session and POST /api/v1/setup.
type SessionResponse struct {
	Authenticated bool    `json:"authenticated"`
	Username      *string `json:"username"`
	NeedsSetup    bool    `json:"needsSetup"`
}

// AboutResponse is returned by GET /api/v1/about.
type AboutResponse struct {
	Bin         string     `json:"bin"`
	Title       string     `json:"title"`
	Version     string     `json:"version"`
	Description string     `json:"description"`
	Author      string     `json:"author"`
	Site        string     `json:"site"`
	Repository  string     `json:"repository"`
	Links       []app.Link `json:"links"`
	License     string     `json:"license"`
}

// DoctorCheck is a single diagnostic check returned by /api/v1/doctor and /api/v1/overview.
type DoctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// DoctorReport is the diagnostic payload returned by /api/v1/doctor.
type DoctorReport struct {
	Checks []DoctorCheck `json:"checks"`
	OK     bool          `json:"ok"`
}

// OverviewServer is the server metadata block of GET /api/v1/overview.
type OverviewServer struct {
	PublicURL       string `json:"publicUrl"`
	MCPURL          string `json:"mcpUrl"`
	Host            string `json:"host"`
	Port            int    `json:"port"`
	StartedAt       string `json:"startedAt"`
	PublicURLLocked bool   `json:"publicUrlLocked"`
}

// OverviewCounts holds the summary counts of GET /api/v1/overview.
type OverviewCounts struct {
	Tools       int `json:"tools"`
	Resources   int `json:"resources"`
	Prompts     int `json:"prompts"`
	Settings    int `json:"settings"`
	Credentials int `json:"credentials"`
}

// OverviewResponse is returned by GET /api/v1/overview.
type OverviewResponse struct {
	About  AboutResponse    `json:"about"`
	Server OverviewServer   `json:"server"`
	Auth   auth.AuthSummary `json:"auth"`
	Doctor DoctorReport     `json:"doctor"`
	Counts OverviewCounts   `json:"counts"`
}

// ToolSummary describes one MCP tool exposed by GET /api/v1/tools.
type ToolSummary struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	ReadOnly    bool           `json:"readOnly"`
}

// ToolCallResponse is returned by POST /api/v1/tools/:name.
type ToolCallResponse struct {
	IsError bool   `json:"isError"`
	Text    string `json:"text"`
	Data    any    `json:"data,omitempty"`
}

// ConfigEntry describes one setting returned by GET/PUT /api/v1/config.
type ConfigEntry struct {
	Key         string   `json:"key"`
	Type        string   `json:"type"`
	Value       any      `json:"value"`
	Default     any      `json:"default"`
	Values      []string `json:"values,omitempty"`
	Description string   `json:"description"`
}

// CredentialEntry is one masked credential returned by GET/PUT /api/v1/credentials.
type CredentialEntry struct {
	Name   string `json:"name"`
	Masked string `json:"masked"`
}

// DocsResponse is returned by GET /api/v1/docs.
type DocsResponse struct {
	Markdown string `json:"markdown"`
}
