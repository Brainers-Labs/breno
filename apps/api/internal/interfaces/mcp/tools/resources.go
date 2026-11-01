package tools

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"company-brain/api/internal/application/knowledgeapi"
	"company-brain/api/internal/interfaces/mcp/registry"
)

// documentURIPrefix is the resource URI of a knowledge item.
const documentURIPrefix = "breno://document/"

// ResourceTemplates advertise what resource families clients can browse,
// for unauthenticated discovery (see interfaces/http/mcp_discovery.go) and
// for any client implementing resources/templates/list. The concrete items
// inside a family are per-user live data: they are only ever listed after
// authentication, through resources/list with a scoped session.
var ResourceTemplates = []registry.ResourceTemplate{
	{
		URITemplate: documentURIPrefix + "{id}",
		Name:        "Document",
		Description: "One readable knowledge item (file, note, link, meeting, synced item) as Markdown",
		MimeType:    "text/markdown",
	},
}

// DocumentResources exposes readable knowledge items as MCP resources
// (server.ResourceProvider), paginated with an opaque offset cursor.
type DocumentResources struct {
	Deps KnowledgeDeps
}

const resourcePage = 50

func (d DocumentResources) ListResources(ctx context.Context, cursor string) ([]registry.Resource, string, error) {
	caller, err := mcpCaller(ctx, d.Deps)
	if err != nil {
		return nil, "", err
	}
	offset := 0
	if cursor != "" {
		if offset, err = strconv.Atoi(cursor); err != nil || offset < 0 {
			return nil, "", fmt.Errorf("invalid cursor")
		}
	}
	page, err := d.Deps.Knowledge.ListDocuments(ctx, caller, knowledgeapi.Filters{}, resourcePage, offset)
	if err != nil {
		return nil, "", err
	}
	if err := filterPage(ctx, d.Deps, caller, page); err != nil {
		return nil, "", err
	}
	out := make([]registry.Resource, 0, len(page.Documents))
	for _, doc := range page.Documents {
		desc := sourceLabel(doc.Provenance)
		if desc != "" {
			desc = "From " + desc
		}
		out = append(out, registry.Resource{URI: documentURIPrefix + doc.ID, Name: doc.Title, Description: desc, MimeType: "text/markdown"})
	}
	next := ""
	if page.HasMore {
		next = strconv.Itoa(page.NextOffset)
	}
	return out, next, nil
}

func (d DocumentResources) ReadResource(ctx context.Context, uri string) (string, string, error) {
	if !strings.HasPrefix(uri, documentURIPrefix) {
		return "", "", knowledgeapi.ErrNotFound
	}
	caller, err := mcpCaller(ctx, d.Deps)
	if err != nil {
		return "", "", err
	}
	c, err := fetchReadable(ctx, d.Deps, caller, strings.TrimPrefix(uri, documentURIPrefix), 0, 200000)
	if err != nil {
		return "", "", err
	}
	text := "# " + c.Title + "\n\n" + c.Text
	if c.Truncated {
		text += fmt.Sprintf("\n\n[truncated at %d of %d characters — use the fetch tool with offset=%d for the rest]", c.NextOffset, c.TotalChars, c.NextOffset)
	}
	return text, "text/markdown", nil
}
