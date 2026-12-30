// OpenAPI 3.1 description of /api/v1 served at GET /api/v1/openapi.json.
//
// Fixed routes are declared below; every registered MCP tool adds
// `POST /api/v1/tools/<name>` with its JSON Schema as the request body.
package server

import (
	"fmt"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
)

type openAPIOp struct {
	summary string
	scope   string
	body    map[string]any
}

func loginBodySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"username", "password"},
		"properties": map[string]any{
			"username": map[string]any{"type": "string", "minLength": 1, "maxLength": 64},
			"password": map[string]any{"type": "string", "minLength": 1, "maxLength": 256},
		},
	}
}

func setupBodySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"setupCode", "username", "password"},
		"properties": map[string]any{
			"setupCode": map[string]any{"type": "string", "minLength": 1, "maxLength": 64},
			"username":  map[string]any{"type": "string", "minLength": 1, "maxLength": 64},
			"password":  map[string]any{"type": "string", "minLength": 1, "maxLength": 256},
		},
	}
}

func configBodySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"key", "value"},
		"properties": map[string]any{
			"key":   map[string]any{"type": "string", "minLength": 1, "maxLength": 200, "description": "Key in dot notation, e.g. output.format."},
			"value": map[string]any{"type": "string", "maxLength": 10000, "description": "Text form, converted by the settings schema."},
		},
	}
}

func credentialBodySchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"name", "value"},
		"properties": map[string]any{
			"name":  map[string]any{"type": "string", "minLength": 1, "maxLength": 64},
			"value": map[string]any{"type": "string", "minLength": 1, "maxLength": 10000},
		},
	}
}

func tokenBodySchema() map[string]any {
	scopes := make([]string, len(auth.Scopes))
	for i, s := range auth.Scopes {
		scopes[i] = string(s)
	}
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"name", "scopes", "expiresAt"},
		"properties": map[string]any{
			"name":   map[string]any{"type": "string", "minLength": 1, "maxLength": 80},
			"scopes": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string", "enum": scopes}},
			"expiresAt": map[string]any{
				"description": "ISO date, or null for no expiry.",
				"anyOf": []map[string]any{
					{"type": "string", "format": "date-time"},
					{"type": "null"},
				},
			},
		},
	}
}

func buildOperation(op openAPIOp) map[string]any {
	out := map[string]any{
		"summary":     op.summary,
		"description": "Scope: " + op.scope + ".",
		"responses": map[string]any{
			"200":     map[string]any{"description": "Success."},
			"default": map[string]any{"description": "Error: { error: { code, message, issues? } }."},
		},
	}
	if op.scope == "public" {
		out["security"] = []any{}
	}
	if op.body != nil {
		out["requestBody"] = map[string]any{
			"required": false,
			"content": map[string]any{
				"application/json": map[string]any{
					"schema": op.body,
				},
			},
		}
	}
	return out
}

// OpenAPIDocument builds the OpenAPI 3.1 document for the running server.
func OpenAPIDocument(ctx *Context, tools []ToolSummary) map[string]any {
	m := app.GetManifest()
	fixed := map[string]map[string]openAPIOp{
		"/api/v1/session": {
			"get":    {summary: "Current web session and whether the first user is missing.", scope: "public"},
			"post":   {summary: "Log in with username and password; sets the session cookie.", scope: "public", body: loginBodySchema()},
			"delete": {summary: "Log out.", scope: "session"},
		},
		"/api/v1/setup": {
			"post": {summary: "Create the first user with the setup code printed by serve.", scope: "public while no user exists", body: setupBodySchema()},
		},
		"/api/v1/about": {
			"get": {summary: "Identity of the binary.", scope: "public"},
		},
		"/api/v1/overview": {
			"get": {summary: "Server URLs, authentication summary, doctor and counts.", scope: "read"},
		},
		"/api/v1/doctor": {
			"get": {summary: "Environment diagnostics.", scope: "read"},
		},
		"/api/v1/docs": {
			"get": {summary: "Embedded documentation in Markdown.", scope: "read"},
		},
		"/api/v1/openapi.json": {
			"get": {summary: "This API described in OpenAPI 3.1.", scope: "public"},
		},
		"/api/v1/tools": {
			"get": {summary: "Every MCP tool with its input JSON Schema.", scope: "read"},
		},
		"/api/v1/cli": {
			"get": {summary: "The CLI documented as an OpenCLI document: every command, argument, option and exit code.", scope: "read"},
		},
		"/api/v1/mcp": {
			"get": {summary: "The MCP catalog: every tool, resource and prompt of the server.", scope: "read"},
		},
		"/api/v1/config": {
			"get": {summary: "Settings keys with effective values.", scope: "read"},
			"put": {summary: "Set one settings key (text value converted by the schema).", scope: "admin", body: configBodySchema()},
		},
		"/api/v1/credentials": {
			"get": {summary: "Credential names with masked values.", scope: "admin"},
			"put": {summary: "Set a credential.", scope: "admin", body: credentialBodySchema()},
		},
		"/api/v1/credentials/{name}": {
			"delete": {summary: "Remove a credential.", scope: "admin"},
		},
		"/api/v1/tokens": {
			"get":  {summary: "API tokens without secrets.", scope: "admin"},
			"post": {summary: "Create an API token; the value is returned once.", scope: "admin", body: tokenBodySchema()},
		},
		"/api/v1/tokens/{id}": {
			"delete": {summary: "Revoke an API token.", scope: "admin"},
		},
		"/api/v1/oauth/clients": {
			"get": {summary: "OAuth clients and their connection state.", scope: "admin"},
		},
		"/api/v1/oauth/clients/{id}": {
			"delete": {summary: "Revoke an OAuth client and its grants.", scope: "admin"},
		},
	}

	paths := map[string]map[string]any{}
	for p, methods := range fixed {
		entry := map[string]any{}
		for method, op := range methods {
			entry[method] = buildOperation(op)
		}
		paths[p] = entry
	}
	for _, tool := range tools {
		summary := tool.Description
		if tool.Title != "" {
			summary = tool.Title + ": " + tool.Description
		}
		scope := "write"
		if tool.ReadOnly {
			scope = "read"
		}
		paths["/api/v1/tools/"+tool.Name] = map[string]any{
			"post": buildOperation(openAPIOp{
				summary: summary,
				scope:   scope,
				body:    tool.InputSchema,
			}),
		}
	}

	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       m.Title + " API",
			"version":     m.Version,
			"description": m.Description,
		},
		"servers": []map[string]any{{"url": ctx.PublicURL()}},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearer": map[string]any{
					"type":        "http",
					"scheme":      "bearer",
					"description": fmt.Sprintf("API token created with %q.", m.Bin+" server token create"),
				},
				"session": map[string]any{
					"type":        "apiKey",
					"in":          "cookie",
					"name":        "session",
					"description": "Web session of the embedded app.",
				},
			},
		},
		"security": []map[string]any{
			{"bearer": []any{}},
			{"session": []any{}},
		},
		"paths": paths,
	}
}
