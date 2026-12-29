// MCP over Streamable HTTP at /mcp.
//
// Stateless: each POST builds a fresh MCP server with the same tools,
// resources and prompts as stdio and answers in JSON. GET and DELETE answer
// 405 Method Not Allowed. Without a valid bearer token the answer is 401
// with WWW-Authenticate pointing to the protected resource metadata so
// ChatGPT, claude.ai and other MCP clients discover OAuth automatically.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

func rpcErrorBody(id any, code int, message string) map[string]any {
	return map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
}

func mergeHeaders(base, extra map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// HandleMCP handles /mcp and /mcp/. Returns false for other paths.
func HandleMCP(w http.ResponseWriter, r *http.Request, ctx *Context, bridge *ToolBridge, streamHandler http.Handler) bool {
	if r.URL.Path != "/mcp" && r.URL.Path != "/mcp/" {
		return false
	}
	cors := CORSHeaders(r, ctx)
	if r.Method == http.MethodOptions {
		WriteNoContent(w, cors)
		return true
	}

	var headerPtr *string
	authValues, hasAuth := r.Header["Authorization"]
	if len(authValues) > 1 {
		SetAuthFailure(r, auth.ReasonMalformed)
		WriteJSON(w, http.StatusUnauthorized, APIErrorBody{
			Error: APIErrorDetail{
				Code:    "unauthenticated",
				Message: "Send a bearer token: an API token or an OAuth access token.",
			},
		}, mergeHeaders(cors, map[string]string{
			"WWW-Authenticate": auth.WWWAuthenticate(ctx.PublicURL(), "invalid_token"),
		}))
		return true
	}
	if hasAuth {
		v := r.Header.Get("Authorization")
		headerPtr = &v
	}
	res, err := auth.CheckBearer(headerPtr, ctx.MCPURL())
	if err != nil {
		WriteError(w, err)
		return true
	}
	if res.Principal == nil {
		SetAuthFailure(r, res.Reason)
		errCode := ""
		if hasAuth {
			errCode = "invalid_token"
		}
		WriteJSON(w, http.StatusUnauthorized, APIErrorBody{
			Error: APIErrorDetail{
				Code:    "unauthenticated",
				Message: "Send a bearer token: an API token or an OAuth access token.",
			},
		}, mergeHeaders(cors, map[string]string{
			"WWW-Authenticate": auth.WWWAuthenticate(ctx.PublicURL(), errCode),
		}))
		return true
	}
	principal := res.Principal
	if !auth.HasScope(principal, auth.ScopeRead) {
		WriteJSON(w, http.StatusForbidden, APIErrorBody{
			Error: APIErrorDetail{
				Code:    "forbidden",
				Message: "This token has no MCP scope.",
			},
		}, cors)
		return true
	}

	if r.Method != http.MethodPost {
		for k, v := range mergeHeaders(cors, map[string]string{"Allow": "POST, OPTIONS"}) {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
		return true
	}

	bodyBytes, err := readBodyBytes(r)
	if err != nil {
		WriteError(w, err)
		return true
	}
	var parsed any
	if err := json.Unmarshal(bodyBytes, &parsed); err != nil {
		WriteJSON(w, http.StatusBadRequest, rpcErrorBody(nil, -32700, "Parse error: send a JSON-RPC message."), cors)
		return true
	}

	if !auth.HasScope(principal, auth.ScopeWrite) {
		var messages []any
		if arr, ok := parsed.([]any); ok {
			messages = arr
		} else {
			messages = []any{parsed}
		}
		readOnly, err := bridge.ReadOnlyToolNames(r.Context())
		if err != nil {
			WriteError(w, err)
			return true
		}
		for _, item := range messages {
			msg, ok := item.(map[string]any)
			if !ok {
				continue
			}
			method, _ := msg["method"].(string)
			if method != "tools/call" {
				continue
			}
			params, _ := msg["params"].(map[string]any)
			name, _ := params["name"].(string)
			if !readOnly[name] {
				WriteJSON(w, http.StatusForbidden, rpcErrorBody(
					msg["id"],
					-32001,
					fmt.Sprintf("Tool %q changes data and needs the \"write\" scope.", name),
				), mergeHeaders(cors, map[string]string{
					"WWW-Authenticate": auth.WWWAuthenticate(ctx.PublicURL(), "insufficient_scope"),
				}))
				return true
			}
		}
	}

	for k, v := range cors {
		w.Header().Set(k, v)
	}
	r2 := r.Clone(context.WithValue(r.Context(), principalKey{}, principal))
	r2.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r2.ContentLength = int64(len(bodyBytes))
	streamHandler.ServeHTTP(w, r2)
	return true
}

type principalKey struct{}

// readOnlyGuard refuses tools that change data after the SDK decoded the
// message, so the scope never depends on two parsers reading the same bytes.
func readOnlyGuard(bridge *ToolBridge) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/call" {
				readOnly, err := bridge.ReadOnlyToolNames(ctx)
				if err != nil {
					return nil, err
				}
				call, ok := req.(*mcp.CallToolRequest)
				if !ok || !readOnly[call.Params.Name] {
					return nil, errors.New("this tool changes data and needs the \"write\" scope")
				}
			}
			return next(ctx, method, req)
		}
	}
}

// newMCPStreamHandler builds the stateless JSON Streamable HTTP handler.
func newMCPStreamHandler(providers mcpserver.Providers, bridge *ToolBridge) http.Handler {
	return mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server {
			srv := mcpserver.NewServer(providers)
			principal, _ := r.Context().Value(principalKey{}).(*auth.Principal)
			if principal == nil || !auth.HasScope(principal, auth.ScopeWrite) {
				srv.AddReceivingMiddleware(readOnlyGuard(bridge))
			}
			return srv
		},
		&mcp.StreamableHTTPOptions{
			Stateless:                  true,
			JSONResponse:               true,
			DisableLocalhostProtection: true,
			MaxRequestBodyBytes:        MaxRequestBodyBytes,
		},
	)
}
