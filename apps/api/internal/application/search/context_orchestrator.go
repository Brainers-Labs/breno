package search

import (
	"company-brain/api/internal/contextengine"
	"company-brain/api/internal/governance/access"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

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
	ObserveWithEnvelope(ctx context.Context, orgID uuid.UUID, layer memDomain.MemoryLayer, key string, val json.RawMessage, prov memDomain.Provenance, env memDomain.Envelope) error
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
	access MemoryAccessFilter // read rule for recalled memory (see filterMemory)
}

// MemoryAccessFilter applies the document read rule to recalled memory
// (satisfied by *access.Checker).
type MemoryAccessFilter interface {
	FilterMemory(ctx context.Context, caller access.Caller, recs []*memDomain.MemoryRecord) ([]*memDomain.MemoryRecord, error)
	FilterDecisions(ctx context.Context, caller access.Caller, ds []*memDomain.DecisionMemory) ([]*memDomain.DecisionMemory, error)
}

// SetAccessFilter wires the read rule for memory recall. Without it, recall
// fails closed to visible, public/internal memories not derived from documents.
func (o *ContextOrchestrator) SetAccessFilter(f MemoryAccessFilter) { o.access = f }

// filterMemory drops memories the asker may not see: someone else's private
// memories, sensitivities without a grant, and anything derived from a
// document the asker cannot read (e.g. "doc:<id>" mirrors, qa evidence).
func (o *ContextOrchestrator) filterMemory(ctx context.Context, orgUUID uuid.UUID, recs []*memDomain.MemoryRecord) []*memDomain.MemoryRecord {
	caller := access.FromContext(ctx)
	caller.OrgID = orgUUID.String()
	if o.access != nil {
		out, err := o.access.FilterMemory(ctx, caller, recs)
		if err != nil {
			o.log.Warn("memory access filter failed — recalling nothing", "error", err)
			return nil
		}
		return out
	}
	viewer, _ := uuid.Parse(caller.UserID)
	out := make([]*memDomain.MemoryRecord, 0, len(recs))
	for _, r := range recs {
		sens := r.Sensitivity
		if r.VisibleTo(viewer) && (sens == "" || sens == "public" || sens == "internal") && len(access.MemoryDocRefs(r)) == 0 {
			out = append(out, r)
		}
	}
	return out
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

// TemporalMemory is the versioned side of memory (satisfied by the memory
// engine). Optional: without it the packet holds current recall only.
type TemporalMemory interface {
	ValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*memDomain.MemoryRecord, error)
	ChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*memDomain.MemoryRecord, error)
	ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*memDomain.DecisionMemory, error)
}

// packetSources adapts the orchestrator's memory to contextengine.Sources.
type packetSources struct{ o *ContextOrchestrator }

func (s packetSources) Recall(ctx context.Context, orgID uuid.UUID, question string) []*memDomain.MemoryRecord {
	return s.o.filterMemory(ctx, orgID, s.o.recall(ctx, orgID, question))
}

func (s packetSources) ListValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*memDomain.MemoryRecord, error) {
	if tm, ok := s.o.memory.(TemporalMemory); ok {
		recs, err := tm.ValidAt(ctx, orgID, t, limit)
		return s.o.filterMemory(ctx, orgID, recs), err
	}
	return nil, nil
}

func (s packetSources) ListChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*memDomain.MemoryRecord, error) {
	if tm, ok := s.o.memory.(TemporalMemory); ok {
		recs, err := tm.ChangedSince(ctx, orgID, since, limit)
		return s.o.filterMemory(ctx, orgID, recs), err
	}
	return nil, nil
}

func (s packetSources) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*memDomain.DecisionMemory, error) {
	tm, ok := s.o.memory.(TemporalMemory)
	if !ok {
		return nil, nil
	}
	ds, err := tm.ListDecisions(ctx, orgID)
	if err != nil || len(ds) == 0 {
		return ds, err
	}
	if s.o.access == nil {
		return nil, nil // decisions cite evidence; without the rule, show none
	}
	caller := access.FromContext(ctx)
	caller.OrgID = orgID.String()
	return s.o.access.FilterDecisions(ctx, caller, ds)
}

// ContextPacket compiles the typed context packet for a question (docs 06
// §8) and renders its prompt section. The packet is also returned to the
// caller as the answer's visible provenance. Returns ("", 0, packet) when
// nothing relevant is remembered.
func (o *ContextOrchestrator) ContextPacket(ctx context.Context, orgID string, question string) (string, int, *contextengine.Packet) {
	orgUUID, err := uuid.Parse(orgID)
	if err != nil {
		return "", 0, nil
	}
	p := contextengine.NewBuilder(packetSources{o}).Build(ctx, orgUUID, question)
	section := contextengine.Render(p, memoryBudgetTokens*4)
	if section == "" {
		return "", 0, p
	}
	return section, len(p.Facts) + len(p.Changes) + len(p.Decisions) + len(p.Conflicts), p
}

// MemorySection renders the context packet's prompt section (kept for
// callers that only need the text, e.g. the agents' memory tool).
func (o *ContextOrchestrator) MemorySection(ctx context.Context, orgID string, question string) (string, int) {
	section, n, _ := o.ContextPacket(ctx, orgID, question)
	return section, n
}

// recall finds memories relevant to the question: semantic first (matches by
// meaning), then substring terms for exact identifiers.
func (o *ContextOrchestrator) recall(ctx context.Context, orgUUID uuid.UUID, question string) []*memDomain.MemoryRecord {
	seen := map[uuid.UUID]bool{}
	var ordered []*memDomain.MemoryRecord
	add := func(recs []*memDomain.MemoryRecord) {
		for _, r := range recs {
			if !seen[r.ID] {
				seen[r.ID] = true
				ordered = append(ordered, r)
			}
		}
	}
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
	return ordered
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
	// A question and its answer belong to the person who asked: the answer may
	// quote their private memories, so it must never become visible to the
	// rest of the workspace. Without an identified asker, keep nothing.
	asker := memDomain.ViewerFrom(ctx)
	if asker == uuid.Nil {
		return nil
	}
	return o.memory.ObserveWithEnvelope(ctx, orgUUID, memDomain.LayerWorking, "qa:"+historyID, val, memDomain.Provenance{
		CreatedBy:      asker,
		Reason:         "ask_brain interaction",
		ConversationID: historyID,
		EvidenceRefs:   docs,
	}, memDomain.Envelope{
		WorkspaceID: orgUUID,
		OwnerID:     &asker,
		Scope:       memDomain.ScopePrivate,
		Sensitivity: "internal",
		Permissions: json.RawMessage(`{}`),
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
