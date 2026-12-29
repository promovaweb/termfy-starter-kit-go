// Bridge between the HTTP API and the MCP tools.
//
// An in-process MCP client connected to mcpserver.NewServer through
// mcp.NewInMemoryTransports lists and invokes the same tools exposed over
// stdio and Streamable HTTP, so any newly registered tool automatically
// appears in GET /api/v1/tools, OpenAPI and POST /api/v1/tools/:name.
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

// ToolBridge maintains a lazy in-process MCP client session for /api/v1/tools
// and scope checks on /mcp.
type ToolBridge struct {
	providers mcpserver.Providers

	mu      sync.Mutex
	session *mcp.ClientSession
	cancel  context.CancelFunc
}

// NewToolBridge builds a ToolBridge backed by the given MCP providers.
func NewToolBridge(providers mcpserver.Providers) *ToolBridge {
	return &ToolBridge{providers: providers}
}

func (b *ToolBridge) connect() (*mcp.ClientSession, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.session != nil {
		return b.session, nil
	}
	m := app.GetManifest()
	srv := mcpserver.NewServer(b.providers)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	runCtx, cancel := context.WithCancel(context.Background())
	go func() {
		_ = srv.Run(runCtx, serverTransport)
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: m.Bin + "-api", Version: m.Version}, nil)
	session, err := client.Connect(runCtx, clientTransport, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	b.session = session
	b.cancel = cancel
	return session, nil
}

// Close shuts down the in-process MCP client and server.
func (b *ToolBridge) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var err error
	if b.session != nil {
		err = b.session.Close()
		b.session = nil
	}
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	return err
}

// ListTools returns every registered MCP tool with its input schema and
// read-only flag.
func (b *ToolBridge) ListTools(ctx context.Context) ([]ToolSummary, error) {
	session, err := b.connect()
	if err != nil {
		return nil, err
	}
	res, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		return nil, err
	}
	out := make([]ToolSummary, 0, len(res.Tools))
	for _, t := range res.Tools {
		schema := map[string]any{"type": "object"}
		if t.InputSchema != nil {
			if raw, err := json.Marshal(t.InputSchema); err == nil {
				var m map[string]any
				if err := json.Unmarshal(raw, &m); err == nil && m != nil {
					schema = m
				}
			}
		}
		readOnly := t.Annotations != nil && t.Annotations.ReadOnlyHint
		out = append(out, ToolSummary{
			Name:        t.Name,
			Title:       t.Title,
			Description: t.Description,
			InputSchema: schema,
			ReadOnly:    readOnly,
		})
	}
	return out, nil
}

// CallTool invokes a registered MCP tool and flattens its result.
func (b *ToolBridge) CallTool(ctx context.Context, name string, args map[string]any) (ToolCallResponse, error) {
	tools, err := b.ListTools(ctx)
	if err != nil {
		return ToolCallResponse{}, err
	}
	found := false
	for _, t := range tools {
		if t.Name == name {
			found = true
			break
		}
	}
	if !found {
		return ToolCallResponse{}, &HTTPError{
			Status:  http.StatusNotFound,
			Code:    "not_found",
			Message: fmt.Sprintf("Tool %q does not exist.", name),
		}
	}
	session, err := b.connect()
	if err != nil {
		return ToolCallResponse{}, err
	}
	if args == nil {
		args = map[string]any{}
	}
	res, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		return ToolCallResponse{}, err
	}
	var texts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			texts = append(texts, tc.Text)
		}
	}
	return ToolCallResponse{
		IsError: res.IsError,
		Text:    strings.Join(texts, "\n"),
		Data:    res.StructuredContent,
	}, nil
}

// ReadOnlyToolNames returns the set of tool names that declare ReadOnlyHint.
func (b *ToolBridge) ReadOnlyToolNames(ctx context.Context) (map[string]bool, error) {
	tools, err := b.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(tools))
	for _, t := range tools {
		if t.ReadOnly {
			out[t.Name] = true
		}
	}
	return out, nil
}
