# Company Brain — How-To Guides (Problem-Oriented)
## Developer Problem-Solving Playbooks

These guides provide recipes for solving practical, real-world development tasks on the Company Brain platform.

---

## 1. Connecting Claude Code to the MCP Server

This guide explains how to connect **Claude Code** (or Claude Desktop) to Company Brain's Model Context Protocol (MCP) server daemon to search the knowledge graph directly from your AI terminals.

### Step 1: Compile the CLI Binary
Make sure the latest `brainers` binary is built and present on your terminal `$PATH`:
```bash
cd apps/cli
go build -o /usr/local/bin/brainers main.go
```

### Step 2: Register the Server in Claude Code
Claude Code reads MCP servers configured globally inside `~/.claude.json`.
1. Open `~/.claude.json` in your code editor.
2. Append the `company-brain` server settings:
   ```json
   {
     "mcpServers": {
       "company-brain": {
         "command": "brainers",
         "args": ["serve", "mcp"]
       }
     }
   }
   ```
3. Restart your Claude Code console. Claude will automatically connect and load the registered tools.

### Step 3: Test the Integration
In your Claude Code prompt, test the connection by asking it to query the database:
```bash
> "Recall what we stored about the VPN setup guidelines in the engineering layer."
```
Claude will invoke the `memory` tool, query Company Brain, and summarize the local database records for you.

---

## 2. Implementing a Custom Connector Adapter

Learn how to write a new integration provider to sync custom corporate sources.

### Step 1: Create the Provider File
Create a new file in `apps/api/internal/connector/providers/myservice.go`. Implement the [ConnectorProvider](file:///home/im-adam/Brainers/apps/api/internal/connector/domain/repository.go#L7) interface, embedding `baseProvider` for default methods:

```go
package providers

import (
	"context"
	"time"
	"company-brain/api/internal/connector/domain"
)

type MyServiceProvider struct {
	baseProvider
}

func NewMyServiceProvider() domain.ConnectorProvider {
	return &MyServiceProvider{}
}

func (p *MyServiceProvider) Manifest() domain.ConnectorManifest {
	return domain.ConnectorManifest{
		ProviderName:     "myservice",
		DisplayName:      "My Service",
		Version:          "1.0.0",
		SupportedObjects: []string{"documents"},
		Capabilities:     p.Capabilities(),
	}
}

func (p *MyServiceProvider) Capabilities() domain.ConnectorCapabilities {
	return domain.ConnectorCapabilities{
		SupportsPolling: true,
	}
}

func (p *MyServiceProvider) SyncDocuments(ctx context.Context, cp *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	// Query your external API here...
	docs := []*domain.CanonicalDocument{
		{
			ExternalID:  "item-001",
			Title:       "My Service Documentation",
			Content:     "Hello from custom service sync adapter!",
			ContentType: "text/plain",
			UpdatedAt:   time.Now(),
		},
	}
	return &domain.SyncResult{
		ObjectType:    "documents",
		Documents:     docs,
		NewCheckpoint: time.Now().Format(time.RFC3339),
		ItemsTotal:    len(docs),
	}, nil
}
```

### Step 2: Register the Adapter
Open [bootstrap.go](file:///home/im-adam/Brainers/apps/api/internal/bootstrap/bootstrap.go#L339) and register your new provider:
```go
connectorRegistry.Register(providers.NewMyServiceProvider())
```

---

## 3. Resolving "Failed to Load Credentials" in Development

Save connector credentials through the API (no database access needed):

```bash
curl -X POST "$API/connectors/$CONNECTOR_ID/credentials" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"auth_type": "pat", "payload": "{\"token\": \"<provider-token>\"}"}'
```

Then trigger a sync with `POST /connectors/$CONNECTOR_ID/sync`. The
credential is validated against the org before saving; a 404 means the
connector id does not belong to your organization.
