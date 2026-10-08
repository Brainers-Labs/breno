package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/application/docattr"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/observability/metrics"
)

// ingestResult hands a SyncResult's items to the knowledge layer as
// canonical SourceItems with full provenance, applies the deletions the
// source reported, and — only when the provider enumerated every live item
// in this (successful) run — trashes previously synced items missing from
// that listing. Returns (ingested, failed); (0, 0) when there is no sink or
// nothing to do.
func (e *SyncEngine) ingestResult(ctx context.Context, connector *domain.Connector, result *domain.SyncResult) (int, int) {
	if e.sink == nil || result == nil {
		return 0, 0
	}
	var ingested, failed int
	outcomes := map[domain.ItemOutcome]int{}
	// Synced items belong to whoever connected the source (unknown → no
	// owner), never to a user who merely pressed "Sync now".
	creator := ""
	if connector.CreatedBy != nil {
		creator = *connector.CreatedBy
	}
	ctx = docattr.WithSourceType(docattr.WithCreator(ctx, creator), docattr.SourceConnector)
	objectType := result.ObjectType
	if objectType == "" {
		objectType = "documents"
	}
	listed := map[string]bool{}

	ingest := func(it domain.SourceItem) {
		it.ConnectionID, it.Provider, it.ObjectType = connector.ID, connector.ProviderName, objectType
		if it.ExternalID != "" {
			listed[it.ExternalID] = true
		}
		if it.Content == "" && !it.Deleted {
			return
		}
		outcome, err := e.sink.IngestItem(ctx, connector.OrgID, it)
		if err != nil {
			failed++
			e.log.Warn("connector content ingestion failed",
				"connector_id", connector.ID, "provider", connector.ProviderName,
				"item", it.Title, "external_id", it.ExternalID, "error", err)
			return
		}
		outcomes[outcome]++
		if outcome != domain.ItemSkipped {
			ingested++
		}
	}

	for _, d := range result.Documents {
		body := d.Content
		if d.SourceURL != "" {
			body = fmt.Sprintf("Source: %s\n\n%s", d.SourceURL, d.Content)
		}
		ingest(domain.SourceItem{
			ExternalID: d.ExternalID, Title: d.Title, Content: nonBlank(d.Content, fmt.Sprintf("# %s\n\n%s", d.Title, body)),
			SourceURL: d.SourceURL, Author: d.Author, SourceCreatedAt: d.CreatedAt, SourceUpdatedAt: d.UpdatedAt,
			MimeType: d.ContentType,
		})
	}
	for _, is := range result.Issues {
		reporter := is.ReporterName
		if reporter == "" {
			reporter = is.ReporterID
		}
		url := is.SourceURL
		if url == "" {
			url = firstMeta(is.Metadata, "html_url", "web_url", "permalink_url", "url")
		}
		ingest(domain.SourceItem{
			ExternalID: is.ExternalID, Title: is.Title,
			Content: nonBlank(is.Title+is.Description, fmt.Sprintf("# Issue: %s\n\nStatus: %s\nReporter: %s\nUpdated: %s\n\n%s",
				is.Title, is.Status, reporter, is.UpdatedAt.Format(time.RFC3339), is.Description)),
			SourceURL: url, Author: reporter, SourceCreatedAt: is.CreatedAt, SourceUpdatedAt: is.UpdatedAt,
			MimeType: "text/markdown",
		})
	}
	for _, w := range result.WikiPages {
		author := w.AuthorName
		if author == "" {
			author = w.AuthorID
		}
		ingest(domain.SourceItem{
			ExternalID: w.ExternalID, Title: w.Title, Content: nonBlank(w.Content, fmt.Sprintf("# %s\n\n%s", w.Title, w.Content)),
			SourceURL: w.SourceURL, Author: author, SourceCreatedAt: w.CreatedAt, SourceUpdatedAt: w.UpdatedAt,
			MimeType: "text/markdown",
		})
	}

	// Messages are batched into one digest document per channel per sync —
	// individual chat lines are too small to extract knowledge from. Each
	// digest is its own item (keyed by its newest message), linking to the
	// channel.
	if len(result.Messages) > 0 {
		byChannel := map[string][]*domain.CanonicalMessage{}
		var order []string
		for _, m := range result.Messages {
			if _, ok := byChannel[m.ChannelID]; !ok {
				order = append(order, m.ChannelID)
			}
			byChannel[m.ChannelID] = append(byChannel[m.ChannelID], m)
		}
		for _, channelID := range order {
			msgs := byChannel[channelID]
			name := channelID
			if n := msgs[0].Metadata["channel_name"]; n != "" {
				name = n
			}
			var b strings.Builder
			fmt.Fprintf(&b, "# %s conversation digest (%s, %d messages)\n\n",
				name, connector.ProviderName, len(msgs))
			first, last := msgs[0], msgs[0]
			authors := map[string]bool{}
			var authorList []string
			for _, m := range msgs {
				fmt.Fprintf(&b, "- [%s] %s: %s\n",
					m.Timestamp.Format("2006-01-02 15:04"), m.AuthorName, m.Content)
				if m.Timestamp.Before(first.Timestamp) {
					first = m
				}
				if m.Timestamp.After(last.Timestamp) {
					last = m
				}
				if m.AuthorName != "" && !authors[m.AuthorName] {
					authors[m.AuthorName] = true
					authorList = append(authorList, m.AuthorName)
				}
			}
			ingest(domain.SourceItem{
				ExternalID:      fmt.Sprintf("%s-%s-%s", connector.ProviderName, name, msgs[len(msgs)-1].ExternalID),
				Title:           name + " digest",
				Content:         b.String(),
				SourceURL:       firstMeta(last.Metadata, "permalink", "channel_url"),
				Author:          strings.Join(authorList, ", "),
				SourceCreatedAt: first.Timestamp,
				SourceUpdatedAt: last.Timestamp,
				MimeType:        "text/markdown",
			})
		}
	}

	// Deletions the source reported (tombstones).
	for _, id := range result.Deleted {
		if id == "" {
			continue
		}
		ingest(domain.SourceItem{ExternalID: id, Deleted: true})
		delete(listed, id) // a tombstone is not a live item
	}

	// Full-listing reconciliation: ONLY after a complete listing in this
	// successful run (a failed run never reaches here; a partial or capped
	// listing leaves ListingComplete false).
	if result.ListingComplete {
		for _, id := range result.ListedIDs {
			listed[id] = true
		}
		for _, id := range result.Deleted {
			delete(listed, id)
		}
		seen := make([]string, 0, len(listed))
		for id := range listed {
			seen = append(seen, id)
		}
		trashed, err := e.sink.ReconcileListing(ctx, connector.OrgID, connector.ID, objectType, seen)
		if err != nil {
			e.log.Warn("connector reconciliation skipped", "connector_id", connector.ID,
				"object_type", objectType, "error", err)
		} else if trashed > 0 {
			outcomes[domain.ItemTrashed] += trashed
			ingested += trashed
		}
	}
	for outcome, n := range outcomes {
		metrics.CountSyncItems(connector.ProviderName, string(outcome), n)
	}
	if failed > 0 {
		metrics.CountSyncItems(connector.ProviderName, "failed", failed)
	}
	if len(outcomes) > 0 {
		e.log.Info("connector items applied", "connector_id", connector.ID, "object_type", objectType,
			"created", outcomes[domain.ItemCreated], "updated", outcomes[domain.ItemUpdated],
			"unchanged", outcomes[domain.ItemUnchanged], "trashed", outcomes[domain.ItemTrashed],
			"skipped", outcomes[domain.ItemSkipped], "failed", failed)
	}
	return ingested, failed
}

// nonBlank returns rendered when probe has non-space content, else "".
func nonBlank(probe, rendered string) string {
	if strings.TrimSpace(probe) == "" {
		return ""
	}
	return rendered
}

// firstMeta returns the first non-empty metadata value among keys.
func firstMeta(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := m[k]; v != "" {
			return v
		}
	}
	return ""
}

// dispatchObjectSync routes to the correct object-type sync method.
func (e *SyncEngine) dispatchObjectSync(
	ctx context.Context,
	provider domain.ConnectorProvider,
	objectType string,
	checkpoint *domain.SyncCheckpoint,
) (*domain.SyncResult, error) {
	switch objectType {
	case "documents":
		return provider.SyncDocuments(ctx, checkpoint)
	case "messages":
		return provider.SyncMessages(ctx, checkpoint)
	case "users":
		return provider.SyncUsers(ctx, checkpoint)
	case "channels":
		return provider.SyncChannels(ctx, checkpoint)
	case "repositories":
		return provider.SyncRepositories(ctx, checkpoint)
	case "issues":
		return provider.SyncIssues(ctx, checkpoint)
	case "attachments":
		return provider.SyncAttachments(ctx, checkpoint)
	case "comments":
		return provider.SyncComments(ctx, checkpoint)
	default:
		return nil, fmt.Errorf("unknown object type: %s", objectType)
	}
}

// resolveObjectTypes returns the active object types for a connector based on its capabilities.
//
// M3 guard (minimal; the scheduler rewrite replaces this): content kinds
// (documents, messages, issues, comments, attachments) are dispatched only
// when the provider declares them in Capabilities().IngestKinds. Dispatching
// "documents" to issue-only providers (Asana, ClickUp, Zendesk, GitLab,
// Linear, Jira) or message-only ones (Teams, Outlook) used to hit
// NotImplemented and burn 5 retries (~15s) per run; a connects-only
// provider (Google Calendar) now gets no content dispatch at all.
func (e *SyncEngine) resolveObjectTypes(caps domain.ConnectorCapabilities) []string {
	types := []string{}
	if caps.DeclaresKind("documents") {
		types = append(types, "documents")
	}
	if caps.SupportsChannels {
		types = append(types, "channels")
	}
	if caps.SupportsUsers {
		types = append(types, "users")
	}
	// Messages only after channels
	for _, k := range []string{"messages", "issues", "comments"} {
		if caps.DeclaresKind(k) {
			types = append(types, k)
		}
	}
	if caps.SupportsAttachments && caps.DeclaresKind("attachments") {
		types = append(types, "attachments")
	}
	return types
}
