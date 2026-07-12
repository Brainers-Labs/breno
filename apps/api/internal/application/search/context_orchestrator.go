package search

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// OrchestratorFlag gates the orchestrator per org so G3 can A/B it live.
const OrchestratorFlag = "context_orchestrator"

// Budget split (P3.1): the answer context is a fixed token budget divided
// across sources. Memory and graph get bounded slices — organizational
// recall and identity context should sharpen answers, never crowd out
// primary evidence.
const (
	totalContextTokens  = 3000
	memoryBudgetTokens  = 450 // ≤15% of the window
	graphBudgetTokens   = 300 // ≤10% of the window
	maxRecalledMemories = 5
	maxGraphEntities    = 4
	maxRecallTerms      = 4
)

// MemorySource is the narrow slice of the memory engine the orchestrator
// needs (satisfied by memoryApp.MemoryEngine).
type MemorySource interface {
	Recall(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, query string) ([]*memDomain.MemoryRecord, error)
	// RecallSemantic recalls by meaning (039); returns nil when the engine
	// has no embedder — callers fall back to substring Recall.
	RecallSemantic(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, query string, limit int) ([]*memDomain.MemoryRecord, error)
	Observe(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, key string, val json.RawMessage, prov memDomain.Provenance) error
}

// FlagChecker is the feature-flag gate (satisfied by featureflags.Service).
type FlagChecker interface {
	IsEnabled(ctx context.Context, orgID, flagKey string) bool
}

// CanonicalEntityContext is one identity-layer row rendered into context.
type CanonicalEntityContext struct {
	ID           string
	Name         string
	EntityType   string
	Description  string
	MentionCount int
	Aliases      []string
}

// GraphSource surfaces canonical identity context (035) for question terms —
// the durable "who/what is this" knowledge that passage retrieval doesn't
// carry. Satisfied by graph.EntityResolver's companion lookup.
type GraphSource interface {
	LookupCanonical(ctx context.Context, orgID, term string, limit int) ([]*CanonicalEntityContext, error)
	// Connections renders ≤2-hop paths between two canonical entities
	// (P4.2 multi-hop reasoning); empty when none exist.
	Connections(ctx context.Context, orgID, canonicalA, canonicalB string, limit int) ([]string, error)
}

// ContextOrchestrator assembles the answer context from multiple sources
// under an explicit token budget (Master Plan P3.1 — the blueprint's Part IV
// box). Foundation leg: working+long-term memory recall alongside evidence;
// graph-neighbor and episodic sections are later P3 legs.
//
// It also closes the observe loop: every answered question is written into
// working memory, so the next related question can recall it.
type ContextOrchestrator struct {
	memory MemorySource
	graph  GraphSource // optional — canonical identity section
	flags  FlagChecker
	log    *slog.Logger
}

func NewContextOrchestrator(memory MemorySource, flags FlagChecker, log *slog.Logger) *ContextOrchestrator {
	return &ContextOrchestrator{memory: memory, flags: flags, log: log}
}

// SetGraphSource enables the canonical-identity context section.
func (o *ContextOrchestrator) SetGraphSource(g GraphSource) { o.graph = g }

// GraphSection renders canonical identities matching the question's terms —
// names, types, descriptions, aliases, mention counts — token-bounded.
// Returns ("", 0) when nothing matches.
func (o *ContextOrchestrator) GraphSection(ctx context.Context, orgID, question string) (string, int) {
	if o.graph == nil {
		return "", 0
	}
	seen := map[string]bool{}
	var ents []*CanonicalEntityContext
	// anchors: the FIRST match per distinct question term. Connection paths
	// must run between different question entities — two matches for the
	// same term (e.g. "PostgreSQL" and "PostgreSQL Audit") are not a pair
	// worth connecting, which made the connections section silently empty.
	var anchors []*CanonicalEntityContext
	for _, term := range recallTerms(question) {
		found, err := o.graph.LookupCanonical(ctx, orgID, term, 2)
		if err != nil {
			o.log.Warn("graph lookup failed", "term", term, "error", err)
			continue
		}
		for i, e := range found {
			if !seen[e.Name] {
				seen[e.Name] = true
				ents = append(ents, e)
				if i == 0 {
					anchors = append(anchors, e)
				}
			}
		}
		if len(ents) >= maxGraphEntities {
			break
		}
	}
	if len(ents) == 0 {
		return "", 0
	}
	if len(ents) > maxGraphEntities {
		ents = ents[:maxGraphEntities]
	}

	var b strings.Builder
	b.WriteString("## Known entities (canonical knowledge-graph identities)\n")
	used, count := 0, 0
	for _, e := range ents {
		desc := e.Description
		if len(desc) > 160 {
			desc = desc[:160] + "…"
		}
		line := fmt.Sprintf("- %s [%s, %d mentions", e.Name, e.EntityType, e.MentionCount)
		if len(e.Aliases) > 0 {
			line += ", aka " + strings.Join(e.Aliases, ", ")
		}
		line += "]"
		if desc != "" {
			line += ": " + desc
		}
		line += "\n"
		lineTokens := len(line) / 4
		if used+lineTokens > graphBudgetTokens {
			break
		}
		b.WriteString(line)
		used += lineTokens
		count++
	}
	if count == 0 {
		return "", 0
	}

	// Multi-hop connections (P4.2): when the question names ≥2 known
	// entities, show how they relate — the "who worked on what that touched
	// Z" knowledge that no single passage carries.
	o.log.Info("graph section assembled", "entities", len(ents), "anchors", len(anchors))
	if len(anchors) >= 2 {
		paths, err := o.graph.Connections(ctx, orgID, anchors[0].ID, anchors[1].ID, 3)
		if err != nil {
			o.log.Warn("graph connections lookup degraded", "error", err)
		}
		o.log.Info("graph connections lookup", "from", anchors[0].Name, "to", anchors[1].Name, "paths", len(paths))
		if err == nil && len(paths) > 0 {
			o.log.Info("graph connections rendered into context",
				"from", anchors[0].Name, "to", anchors[1].Name, "paths", len(paths))
			line := "Known connections:\n"
			for _, p := range paths {
				line += "  " + p + "\n"
			}
			if used+len(line)/4 <= graphBudgetTokens {
				b.WriteString(line)
			}
		}
	}
	return b.String(), count
}

// Enabled reports whether the org has the orchestrator turned on.
func (o *ContextOrchestrator) Enabled(ctx context.Context, orgID string) bool {
	return o != nil && o.flags != nil && o.flags.IsEnabled(ctx, orgID, OrchestratorFlag)
}

// MemorySection recalls organizational memory relevant to the question and
// renders it as a labeled, token-bounded context section. Returns ("", 0)
// when nothing relevant is remembered — the answer path then behaves exactly
// as before, which is what makes the G3 A/B clean.
func (o *ContextOrchestrator) MemorySection(ctx context.Context, orgID string, question string) (string, int) {
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return "", 0
	}

	seen := map[uuid.UUID]*memDomain.MemoryRecord{}
	var ordered []*memDomain.MemoryRecord
	add := func(recs []*memDomain.MemoryRecord) {
		for _, r := range recs {
			if _, dup := seen[r.ID]; !dup {
				seen[r.ID] = r
				ordered = append(ordered, r)
			}
		}
	}
	// Semantic recall first (039): matches by meaning, so "K8s rollout" can
	// recall a Kubernetes-deployment memory. Substring term recall remains
	// as the fallback for exact identifiers the embedding may miss.
	for _, layer := range []memDomain.MemoryLayer{memDomain.LayerWorking, memDomain.LayerLongTerm} {
		recs, err := o.memory.RecallSemantic(ctx, orgUUID, layer, question, maxRecalledMemories)
		if err != nil {
			o.log.Warn("semantic memory recall degraded", "layer", layer, "error", err)
		}
		add(recs)
	}
	for _, layer := range []memDomain.MemoryLayer{memDomain.LayerWorking, memDomain.LayerLongTerm} {
		for _, term := range recallTerms(question) {
			recs, err := o.memory.Recall(ctx, orgUUID, layer, term)
			if err != nil {
				o.log.Warn("memory recall failed", "layer", layer, "term", term, "error", err)
				continue
			}
			add(recs)
		}
	}
	if len(ordered) == 0 {
		return "", 0
	}
	// User corrections are authoritative: they outrank every prior answer,
	// regardless of usage-based recall ranking (Gate G4 — a correction must
	// visibly change the next related answer).
	sort.SliceStable(ordered, func(i, j int) bool {
		ci := strings.HasPrefix(ordered[i].Key, "correction:")
		cj := strings.HasPrefix(ordered[j].Key, "correction:")
		return ci && !cj
	})
	if len(ordered) > maxRecalledMemories {
		ordered = ordered[:maxRecalledMemories]
	}

	var b strings.Builder
	b.WriteString("## Organizational memory (recalled from prior interactions — secondary to Evidence; USER CORRECTION entries override prior answers)\n")
	used := 0
	count := 0
	for _, r := range ordered {
		line := fmt.Sprintf("- [%s memory, confidence %.2f] %s\n", r.Layer, r.Confidence, compactValue(r.Value))
		lineTokens := len(line) / 4 // chars→tokens heuristic, consistent with chunker
		if used+lineTokens > memoryBudgetTokens {
			break
		}
		b.WriteString(line)
		used += lineTokens
		count++
	}
	if count == 0 {
		return "", 0
	}
	return b.String(), count
}

// ObserveInteraction writes an answered question into working memory so
// subsequent related questions can recall it. Non-fatal by contract — the
// caller logs, never fails the answer.
func (o *ContextOrchestrator) ObserveInteraction(ctx context.Context, orgID, historyID, question, answer string, confidence float64, docs []string) error {
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return err
	}
	val, err := json.Marshal(map[string]interface{}{
		"question":   question,
		"answer":     answer,
		"confidence": confidence,
		"documents":  docs,
	})
	if err != nil {
		return err
	}
	return o.memory.Observe(ctx, orgUUID, memDomain.LayerWorking, "qa:"+historyID, val, memDomain.Provenance{
		Reason:         "ask_brain interaction",
		ConversationID: historyID,
		EvidenceRefs:   docs,
	})
}

// recallTerms extracts up to maxRecallTerms significant words from the
// question for substring recall.
func recallTerms(question string) []string {
	stop := map[string]bool{
		"what": true, "which": true, "where": true, "when": true, "who": true,
		"how": true, "why": true, "does": true, "the": true, "and": true,
		"are": true, "our": true, "for": true, "with": true, "about": true,
		"from": true, "this": true, "that": true, "into": true, "have": true,
	}
	var terms []string
	for _, w := range strings.Fields(strings.ToLower(question)) {
		w = strings.Trim(w, "?.,!:;\"'()")
		if len(w) > 3 && !stop[w] {
			terms = append(terms, w)
			if len(terms) == maxRecallTerms {
				break
			}
		}
	}
	return terms
}

// compactValue renders a memory value payload as a single context line.
func compactValue(raw json.RawMessage) string {
	var corr struct {
		Question   string `json:"question"`
		Correction string `json:"correction"`
	}
	if err := json.Unmarshal(raw, &corr); err == nil && corr.Correction != "" {
		return fmt.Sprintf("USER CORRECTION (authoritative) — for %q the correct answer is: %s", corr.Question, corr.Correction)
	}
	var payload struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && payload.Question != "" {
		a := payload.Answer
		if len(a) > 300 {
			a = a[:300] + "…"
		}
		return fmt.Sprintf("Previously asked %q → %s", payload.Question, a)
	}
	s := string(raw)
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
