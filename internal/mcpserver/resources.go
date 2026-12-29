// Resources: passive reads of identity, exit codes and documentation.
//
// URIs use the `<bin>://` scheme to avoid collisions with other servers in
// the same client. The `skill/{topic}` template lists one concrete
// resource per topic and supports completion of the topic variable.
package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

// resourceCatalog returns the catalog entries of every registered resource and template.
func resourceCatalog() []ResourceCatalogEntry {
	scheme := app.GetManifest().Bin
	return []ResourceCatalogEntry{
		{URI: scheme + "://about", Name: "about", Description: "Binary identity and runtime as JSON."},
		{URI: scheme + "://exit-codes", Name: "exit-codes", Description: "Exit-code table as JSON."},
		{URI: scheme + "://skill", Name: "skill", Description: "Full documentation in Markdown."},
		{
			URI:         scheme + "://skill/{topic}",
			Name:        "skill-topic",
			Description: fmt.Sprintf("One documentation section. Topics: %s.", strings.Join(skill.Topics, ", ")),
		},
	}
}

// registerResources registers the fixed resources, the concrete topic
// resources listed by the template and the skill/{topic} template itself.
func registerResources(server *mcp.Server, p Providers) {
	scheme := app.GetManifest().Bin

	server.AddResource(&mcp.Resource{
		URI: scheme + "://about", Name: "about", Title: "About the binary",
		Description: "Identity and runtime as JSON.", MIMEType: "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if p.About == nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		text, err := cli.MarshalJSONIndent(p.About())
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{
			{URI: req.Params.URI, MIMEType: "application/json", Text: text},
		}}, nil
	})

	server.AddResource(&mcp.Resource{
		URI: scheme + "://exit-codes", Name: "exit-codes", Title: "Exit codes",
		Description: "Exit-code table as JSON.", MIMEType: "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		text, err := cli.MarshalJSONIndent(map[string]any{"codes": app.ExitCodeDescriptions()})
		if err != nil {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{
			{URI: req.Params.URI, MIMEType: "application/json", Text: text},
		}}, nil
	})

	server.AddResource(&mcp.Resource{
		URI: scheme + "://skill", Name: "skill", Title: "Full documentation",
		Description: "All the embedded documentation in Markdown.", MIMEType: "text/markdown",
	}, skillResourceHandler(p, ""))

	// Concrete resources expanded from the template, so resources/list
	// shows one entry per topic just like the reference implementation.
	for _, topic := range skill.Topics {
		t := topic
		server.AddResource(&mcp.Resource{
			URI: scheme + "://skill/" + t, Name: "skill-" + t, Title: "Documentation: " + t,
			Description: "One section of the embedded documentation.", MIMEType: "text/markdown",
		}, skillResourceHandler(p, t))
	}

	server.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: scheme + "://skill/{topic}", Name: "skill-topic", Title: "Documentation section",
		Description: "One section of the embedded documentation.", MIMEType: "text/markdown",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		topic := strings.TrimPrefix(req.Params.URI, scheme+"://skill/")
		return readSkillResource(p, req.Params.URI, topic)
	})
}

// skillResourceHandler returns a resource handler for a fixed topic (empty means the full documentation).
func skillResourceHandler(p Providers, topic string) mcp.ResourceHandler {
	return func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return readSkillResource(p, req.Params.URI, topic)
	}
}

// readSkillResource reads one documentation section as a Markdown resource.
func readSkillResource(p Providers, uri, topic string) (*mcp.ReadResourceResult, error) {
	if p.SkillText == nil {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	if topic != "" {
		valid := false
		for _, t := range skill.Topics {
			if t == topic {
				valid = true
				break
			}
		}
		if !valid {
			return nil, mcp.ResourceNotFoundError(uri)
		}
	}
	text, err := p.SkillText(topic)
	if err != nil {
		return nil, mcp.ResourceNotFoundError(uri)
	}
	return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{
		{URI: uri, MIMEType: "text/markdown", Text: text},
	}}, nil
}
