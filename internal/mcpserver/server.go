// Package mcpserver implements the Model Context Protocol server over stdio.
//
// Tools, resources and prompts are declared once in this package. The same
// declarations feed the MCP discovery methods (tools/list, resources/list,
// prompts/list) and the `mcp --list` catalog, so the two surfaces cannot
// drift apart. No tool returns the value of a credential and no tool writes
// to disk: writes stay in the CLI, where a human confirms them.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

// Providers supplies the shared data collectors used by the MCP handlers.
//
// The CLI command package injects the same collectors behind the `about`
// and `doctor` commands and the `--skill` documentation, so every surface
// reports identical data. A nil provider makes the related tool answer with
// an error result instead of leaking an internal failure.
type Providers struct {
	// About returns the structured payload of the `about` tool.
	About func() any
	// Doctor returns the structured diagnostics payload and whether it is ok.
	Doctor func() (data any, ok bool)
	// SkillText returns the embedded documentation, whole or by topic.
	SkillText func(topic string) (string, error)
	// ServerStatus returns the structured payload of the `server_status` tool.
	ServerStatus func(ctx context.Context) (any, error)
	// CLIDocument returns the OpenCLI document of the command registry,
	// served by GET /api/v1/cli as the user documentation of the CLI.
	CLIDocument func() any
	// ExtraTools registers additional tools on every MCP server built with
	// these providers (used by derived projects and template tests).
	ExtraTools func(*mcp.Server)
}

// ToolCatalogEntry describes one registered tool in the `mcp --list` catalog.
type ToolCatalogEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ResourceCatalogEntry describes one registered resource in the catalog.
type ResourceCatalogEntry struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// PromptCatalogEntry describes one registered prompt in the catalog.
type PromptCatalogEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Catalog is the `mcp --list` payload: server identity plus every tool,
// resource and prompt declared in this package.
type Catalog struct {
	Name      string                 `json:"name"`
	Version   string                 `json:"version"`
	Tools     []ToolCatalogEntry     `json:"tools"`
	Resources []ResourceCatalogEntry `json:"resources"`
	Prompts   []PromptCatalogEntry   `json:"prompts"`
}

// toolHandler handles one tool call. Expected failures are reported inside
// the returned result with IsError set; a non-nil error is reserved for
// protocol-level failures and never reaches the client as internal detail.
type toolHandler func(ctx context.Context, args json.RawMessage) (*mcp.CallToolResult, error)

// toolDef is the single declaration of one MCP tool: catalog metadata,
// wire metadata (title, descriptions, schemas, annotations) and handler.
type toolDef struct {
	name               string
	title              string
	catalogDescription string
	description        string
	inputSchema        string
	outputSchema       string
	// annotations tells clients and the web mode what the tool does. A tool
	// without annotations is not read-only: it needs the `write` scope.
	annotations *mcp.ToolAnnotations
	handler     toolHandler
}

// readOnly returns the annotations of a tool that only reads.
func readOnly() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true}
}

// buildToolDefs assembles the tool declarations of every group, in catalog order.
func buildToolDefs(p Providers) []toolDef {
	defs := make([]toolDef, 0, 9)
	defs = append(defs, baseToolDefs(p)...)
	defs = append(defs, configToolDefs()...)
	defs = append(defs, doctorToolDefs(p)...)
	defs = append(defs, serverToolDefs(p)...)
	return defs
}

// DescribeServer returns the `mcp --list` catalog derived from the same
// declarations used to register the server, without opening a transport.
func DescribeServer() Catalog {
	m := app.GetManifest()
	cat := Catalog{
		Name:    m.Bin,
		Version: m.Version,
		Tools:   []ToolCatalogEntry{},
	}
	for _, d := range buildToolDefs(Providers{}) {
		cat.Tools = append(cat.Tools, ToolCatalogEntry{Name: d.name, Description: d.catalogDescription})
	}
	cat.Resources = resourceCatalog()
	cat.Prompts = []PromptCatalogEntry{{Name: operatePromptName, Description: operateCatalogDescription}}
	return cat
}

// NewServer builds an MCP server with every tool, resource and prompt registered.
func NewServer(p Providers) *mcp.Server {
	m := app.GetManifest()
	server := mcp.NewServer(
		&mcp.Implementation{Name: m.Bin, Version: m.Version},
		&mcp.ServerOptions{
			Instructions: fmt.Sprintf(
				"%s: %s Use the \"skill\" tool or the %s://skill/cli resource to read the full documentation before calling other tools. No tool returns credential values.",
				m.Title, m.Description, m.Bin,
			),
			CompletionHandler: completionHandler,
		},
	)
	for _, d := range buildToolDefs(p) {
		def := d
		tool := &mcp.Tool{
			Name:        def.name,
			Title:       def.title,
			Description: def.description,
			InputSchema: json.RawMessage(def.inputSchema),
			Annotations: def.annotations,
		}
		if def.outputSchema != "" {
			tool.OutputSchema = json.RawMessage(def.outputSchema)
		}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if def.handler == nil {
				return errorResult("Tool is not available."), nil
			}
			return def.handler(ctx, rawArguments(req))
		})
	}
	registerResources(server, p)
	registerPrompts(server)
	if p.ExtraTools != nil {
		p.ExtraTools(server)
	}
	return server
}

// RunStdio serves the MCP server on stdin/stdout until the client closes
// stdin (EOF) or the process receives SIGINT or SIGTERM. Stdout carries
// JSON-RPC frames only; the startup diagnostic goes to stderr.
func RunStdio(p Providers, stderr io.Writer) error {
	m := app.GetManifest()
	// main.go exits immediately on SIGINT for the CLI. While the stdio server
	// runs, it owns SIGINT so it can close the transport cleanly.
	signal.Reset(os.Interrupt, syscall.SIGINT)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if stderr != nil {
		fmt.Fprintf(stderr, "%s mcp: stdio server running (pid %d)\n", m.Bin, os.Getpid())
	}
	err := NewServer(p).Run(ctx, &mcp.StdioTransport{})
	if err != nil && ctx.Err() != nil {
		// A signal cancelled the context: shut down cleanly.
		return nil
	}
	return err
}

// completionHandler completes the {topic} variable of the skill resource
// template and the task argument is intentionally not completed.
func completionHandler(_ context.Context, req *mcp.CompleteRequest) (*mcp.CompleteResult, error) {
	values := []string{}
	if req.Params.Ref != nil && req.Params.Ref.Type == "ref/resource" &&
		strings.HasSuffix(req.Params.Ref.URI, "://skill/{topic}") && req.Params.Argument.Name == "topic" {
		for _, topic := range skill.Topics {
			if strings.HasPrefix(topic, req.Params.Argument.Value) {
				values = append(values, topic)
			}
		}
	}
	return &mcp.CompleteResult{Completion: mcp.CompletionResultDetails{Values: values, Total: len(values), HasMore: false}}, nil
}

// rawArguments extracts the raw JSON arguments of a tool call, defaulting to an empty object.
func rawArguments(req *mcp.CallToolRequest) json.RawMessage {
	if req == nil || req.Params == nil || len(req.Params.Arguments) == 0 {
		return json.RawMessage("{}")
	}
	return req.Params.Arguments
}

// errorResult builds a tool result that reports an expected failure without internal detail.
func errorResult(message string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: message}},
		IsError: true,
	}
}

// structuredResult builds a tool result whose text and structured content carry the same payload.
func structuredResult(data any, isError bool) (*mcp.CallToolResult, error) {
	text, err := cli.MarshalJSONIndent(data)
	if err != nil {
		return errorResult("Failed to serialize the tool result."), nil
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: text}},
		StructuredContent: data,
		IsError:           isError,
	}, nil
}
