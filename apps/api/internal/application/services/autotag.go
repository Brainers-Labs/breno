package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"company-brain/api/internal/ai/prompts"
	"company-brain/api/internal/ai/providers"
)

const (
	maxAutoTags   = 5
	maxTagLength  = 40
	tagInputLimit = 2000 // chars of raw text used when no brief exists
)

// autoTagDocument fills a document's empty tag list from its brief (stage
// 14b). Documents the user already tagged are left exactly as they are.
//
// The brief is the preferred input — it's already a distillation, so the
// tagging call is cheap and focused. A document whose every chunk summary
// failed still gets tagged from the head of its normalized text, because a
// card with no tags never surfaces in topic grouping at all.
func (s *AIPipelineService) autoTagDocument(ctx context.Context, orgID, docID string, existingTags []string, title, brief, normalizedText string) {
	if len(existingTags) > 0 {
		return
	}
	if err := s.generateAndPersistTags(ctx, orgID, docID, title, brief, normalizedText); err != nil {
		s.log.Warn("auto-tag failed — document stays untagged", "doc_id", docID, "error", err)
	}
}

// RetagDocument re-runs tagging for a document regardless of its existing
// tags — the bulk "Tag" action (PE audit item 10). Unlike the automatic
// pipeline's autoTagDocument, this is a deliberate user request to replace
// whatever tags exist, so it skips the "leave already-tagged docs alone"
// guard. Reads the document's title and already-computed brief (no re-
// extraction needed) rather than requiring a full re-process.
func (s *AIPipelineService) RetagDocument(ctx context.Context, orgID, docID string) error {
	doc, err := s.docRepo.GetByIDForOrg(ctx, docID, orgID)
	if err != nil {
		return fmt.Errorf("document not found: %w", err)
	}
	brief := ""
	if s.analysisRepo != nil {
		if analysis, err := s.analysisRepo.GetByDocument(ctx, docID); err == nil {
			brief = analysis.Summary
		}
	}
	return s.generateAndPersistTags(ctx, orgID, docID, doc.Title, brief, "")
}

// generateAndPersistTags is the shared core of automatic and manual tagging:
// build the prompt, call the model, parse and persist. brief is preferred
// input; normalizedText is only used as a fallback when there's no brief yet
// (the automatic pipeline path, mid-processing).
func (s *AIPipelineService) generateAndPersistTags(ctx context.Context, orgID, docID, title, brief, normalizedText string) error {
	if orgID == "" {
		// UpdateTags is org-scoped by design; without a tenant this write
		// cannot be made safely.
		return fmt.Errorf("no org id for document %s", docID)
	}

	input := strings.TrimSpace(brief)
	if input == "" {
		input = strings.TrimSpace(normalizedText)
		if len(input) > tagInputLimit {
			input = input[:tagInputLimit]
		}
	}
	if input == "" {
		return fmt.Errorf("no summary or text available to tag from")
	}

	p := prompts.BuildTagsPrompt(title, input)
	resp, err := s.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		JSONMode:     true,
	})
	if err != nil {
		return fmt.Errorf("tag generation failed: %w", err)
	}

	tags := parseTagsReply(resp.Content)
	if len(tags) == 0 {
		return fmt.Errorf("model produced no usable tags")
	}

	if err := s.docRepo.UpdateTags(ctx, docID, orgID, tags); err != nil {
		return fmt.Errorf("failed to persist tags: %w", err)
	}
	s.log.Info("document tagged", "doc_id", docID, "tags", tags)
	return nil
}

// parseTagsReply extracts and normalizes the tag list from the model's JSON
// reply. Models sometimes wrap JSON in a markdown fence despite instructions,
// so the parse is tolerant of that one deviation and strict about the rest.
func parseTagsReply(reply string) []string {
	cleaned := strings.TrimSpace(reply)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var parsed struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return nil
	}
	return normalizeTags(parsed.Tags)
}

// normalizeTags enforces the tag form the prompt asks for, defensively:
// lowercase, trimmed, no leading '#', deduplicated, length- and count-capped.
// The model usually complies; this guarantees it.
func normalizeTags(raw []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range raw {
		tag := strings.ToLower(strings.TrimSpace(t))
		tag = strings.TrimPrefix(tag, "#")
		tag = strings.Join(strings.Fields(tag), " ") // collapse internal runs of whitespace
		if tag == "" || len(tag) > maxTagLength || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
		if len(out) == maxAutoTags {
			break
		}
	}
	return out
}
