package http

import (
	"encoding/json"
	"net/http"
	"strings"

	"company-brain/api/internal/application/platform"
	mcpprotocol "company-brain/api/internal/interfaces/mcp/protocol"
	mcpreg "company-brain/api/internal/interfaces/mcp/registry"
)

// MCPDiscoveryHandler describes Breno's MCP surface without authentication,
// so external registries and connectors can check what is served and how to
// authenticate before attempting a connection. The content is assembled from
// the live objects (protocol constants, the OAuth configuration, the tool
// registry) — nothing in the document is hardcoded that the server knows
// dynamically.
type MCPDiscoveryHandler struct {
	issuer    string
	resource  string
	registry  *mcpreg.ToolRegistry
	templates []mcpreg.ResourceTemplate
}

func NewMCPDiscoveryHandler(issuer, resource string, registry *mcpreg.ToolRegistry, templates []mcpreg.ResourceTemplate) *MCPDiscoveryHandler {
	return &MCPDiscoveryHandler{issuer: strings.TrimRight(issuer, "/"), resource: resource, registry: registry, templates: templates}
}

func (h *MCPDiscoveryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	doc := mcpDiscoveryDoc{
		Product:     "breno",
		Description: "Breno's MCP server: search, read, ask, export and (with approval) write knowledge from your workspace.",
		Protocol: mcpProtocolInfo{
			Name:     "modelcontextprotocol",
			Versions: mcpprotocol.SupportedProtocolVersions,
			Latest:   mcpprotocol.LatestProtocolVersion,
		},
		Endpoints: mcpEndpoints{
			MCPOAuth:            h.issuer + "/mcp",
			MCPAccessToken:      h.issuer + "/api/v1/mcp/external",
			AuthorizationServer: h.issuer + "/.well-known/oauth-authorization-server",
			ProtectedResource:   h.resource,
			OAuthRegistration:   h.issuer + "/oauth/register",
		},
		// #nosec G101 -- auth metadata, not credentials
		Auth: []mcpAuthMethod{
			{
				Type:        "oauth2",
				Description: "OAuth 2.1 with dynamic client registration and PKCE (MCP authorization spec 2025-06-18).",
				Metadata:    h.issuer + "/.well-known/oauth-authorization-server",
				Resource:    h.resource,
			},
			{
				Type:        "personal_access_token",
				Description: "Bearer personal access token (created in the web app's Connect AI).",
				TokenPrefix: "sirmx_mcp_",
				Header:      "Authorization: Bearer <token>",
				Scopes:      platform.ValidMCPScopes,
			},
		},
		Docs: h.issuer + "/docs/connect-ai/mcp-server",
	}

	for _, t := range h.registry.ListTools() {
		ti := mcpToolInfo{Title: t.Title, Name: t.Name}
		if t.Annotations != nil {
			ti.ReadOnly = t.Annotations.ReadOnlyHint
		}
		doc.Tools = append(doc.Tools, ti)
	}
	for _, p := range h.registry.ListPrompts() {
		doc.Prompts = append(doc.Prompts, mcpPromptInfo{
			Name:        p.Name,
			Description: p.Description,
		})
	}
	for _, res := range h.registry.ListResources() {
		doc.Resources = append(doc.Resources, mcpResourceInfo{
			URI:      res.URI,
			Name:     res.Name,
			MimeType: res.MimeType,
		})
	}
	doc.ResourceTemplates = h.templates

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}

type mcpDiscoveryDoc struct {
	Product           string                    `json:"product"`
	Description       string                    `json:"description"`
	Protocol          mcpProtocolInfo           `json:"protocol"`
	Endpoints         mcpEndpoints              `json:"endpoints"`
	Auth              []mcpAuthMethod           `json:"auth"`
	Tools             []mcpToolInfo             `json:"tools"`
	Prompts           []mcpPromptInfo           `json:"prompts"`
	Resources         []mcpResourceInfo         `json:"resources"`
	ResourceTemplates []mcpreg.ResourceTemplate `json:"resource_templates"`
	Docs              string                    `json:"docs"`
}

type mcpProtocolInfo struct {
	Name     string   `json:"name"`
	Versions []string `json:"versions"`
	Latest   string   `json:"latest"`
}

type mcpEndpoints struct {
	MCPOAuth            string `json:"mcp_oauth"`
	MCPAccessToken      string `json:"mcp_bearer"`
	AuthorizationServer string `json:"authorization_server"`
	ProtectedResource   string `json:"protected_resource"`
	OAuthRegistration   string `json:"oauth_registration"`
}

type mcpAuthMethod struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Metadata    string   `json:"metadata,omitempty"`
	Resource    string   `json:"resource,omitempty"`
	TokenPrefix string   `json:"token_prefix,omitempty"`
	Header      string   `json:"header,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`
}

type mcpToolInfo struct {
	Name     string `json:"name"`
	Title    string `json:"title,omitempty"`
	ReadOnly bool   `json:"read_only"`
}

type mcpPromptInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type mcpResourceInfo struct {
	URI      string `json:"uri"`
	Name     string `json:"name,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
}
