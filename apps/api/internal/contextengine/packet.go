package contextengine

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"

	"github.com/google/uuid"
)

// Fact is one remembered fact with its provenance and validity (docs 06 §6).
type Fact struct {
	ID           uuid.UUID  `json:"id"`
	Key          string     `json:"key"`
	Text         string     `json:"text"`
	Status       string     `json:"status"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	ObservedAt   time.Time  `json:"observed_at"`
	SupersededBy *uuid.UUID `json:"superseded_by,omitempty"`
	Verification string     `json:"verification"`
	Confidence   float64    `json:"confidence"`
	Source       string     `json:"source,omitempty"`
	Private      bool       `json:"private"`
	// Kind distinguishes durable facts from remembered Q&A and corrections.
	Kind string `json:"kind"` // fact | correction | previous_answer
}

// Change is how a fact moved in a period.
type Change struct {
	Kind     string `json:"kind"` // added | replaced | ended
	Fact     Fact   `json:"fact"`
	Previous *Fact  `json:"previous,omitempty"`
}

// Decision is a recorded decision with its rationale and evidence.
type Decision struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description,omitempty"`
	Rationale    string    `json:"rationale,omitempty"`
	Rejected     []string  `json:"rejected_alternatives,omitempty"`
	DecidedAt    time.Time `json:"decided_at"`
	Status       string    `json:"status"`
	SourceType   string    `json:"source_type"`
	SourceID     string    `json:"source_id,omitempty"`
	EvidenceRefs []string  `json:"evidence_refs,omitempty"`
}

// Packet is the bounded context for one request (docs 06 §8).
type Packet struct {
	Intent Intent `json:"intent"`
	// Facts true now (current questions) or at Intent.AsOf.
	Facts []Fact `json:"facts"`
	// Later versions of facts that changed after Intent.AsOf.
	LaterVersions []Fact   `json:"later_versions,omitempty"`
	Changes       []Change `json:"changes,omitempty"`
	// MoreChanges counts changes left out to keep the packet bounded.
	MoreChanges int        `json:"more_changes,omitempty"`
	Decisions   []Decision `json:"decisions,omitempty"`
	// Conflicts are facts marked disputed or contested: shown, never merged.
	Conflicts []Fact `json:"conflicts,omitempty"`
}

// Empty reports whether the packet carries nothing.
func (p *Packet) Empty() bool {
	return len(p.Facts) == 0 && len(p.Changes) == 0 && len(p.Decisions) == 0 && len(p.Conflicts) == 0
}

// Sources is what the builder reads. Visibility (private memory) and the
// workspace boundary are enforced by the memory repository underneath.
type Sources interface {
	// Recall returns memories relevant to the question (semantic + lexical).
	Recall(ctx context.Context, orgID uuid.UUID, question string) []*domain.MemoryRecord
	ListValidAt(ctx context.Context, orgID uuid.UUID, t time.Time, limit int) ([]*domain.MemoryRecord, error)
	ListChangedSince(ctx context.Context, orgID uuid.UUID, since time.Time, limit int) ([]*domain.MemoryRecord, error)
	ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.DecisionMemory, error)
}

// Limits bound the packet.
const (
	maxFacts     = 12
	maxChanges   = 8
	maxDecisions = 5
)

// Builder compiles packets.
type Builder struct {
	src Sources
	now func() time.Time
}

func NewBuilder(src Sources) *Builder { return &Builder{src: src, now: time.Now} }

// SetClock replaces time.Now (tests).
func (b *Builder) SetClock(now func() time.Time) { b.now = now }

// Build compiles the packet for question in orgID.
func (b *Builder) Build(ctx context.Context, orgID uuid.UUID, question string) *Packet {
	now := b.now()
	in := Parse(question, now)
	p := &Packet{Intent: in}

	switch in.Kind {
	case IntentAsOf:
		b.asOf(ctx, orgID, question, *in.AsOf, p)
	case IntentChanges:
		b.changes(ctx, orgID, *in.Since, p)
	default:
		b.current(ctx, orgID, question, now, p)
	}
	b.decisions(ctx, orgID, now, p)
	return p
}

func (b *Builder) current(ctx context.Context, orgID uuid.UUID, question string, now time.Time, p *Packet) {
	seen := map[uuid.UUID]bool{}
	for _, r := range b.src.Recall(ctx, orgID, question) {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if !r.IsCurrent(now) {
			continue // superseded, archived, or not yet / no longer true
		}
		f := toFact(r)
		if isConflict(r) {
			p.Conflicts = append(p.Conflicts, f)
		}
		p.Facts = append(p.Facts, f)
	}
	sortFacts(p.Facts)
	p.Facts = capFacts(p.Facts, maxFacts)
}

// asOf answers "what was true then": facts valid at t that match the
// question, plus the versions that replaced them since — so the answer can
// say "it changed later" without using the new value for the old question.
func (b *Builder) asOf(ctx context.Context, orgID uuid.UUID, question string, t time.Time, p *Packet) {
	recs, err := b.src.ListValidAt(ctx, orgID, t, 300)
	if err != nil {
		return
	}
	matched := map[string]bool{}
	for _, r := range recs {
		if !matches(r, p.Intent.Terms) {
			continue
		}
		p.Facts = append(p.Facts, toFact(r))
		matched[domain.BaseKey(r.Key)] = true
	}
	sortFacts(p.Facts)
	p.Facts = capFacts(p.Facts, maxFacts)
	// Current versions of those facts, when they changed after t.
	now := b.now()
	seen := map[uuid.UUID]bool{}
	for _, r := range b.src.Recall(ctx, orgID, question) {
		if !seen[r.ID] && r.IsCurrent(now) && matched[domain.BaseKey(r.Key)] && r.ValidFrom.After(t) {
			seen[r.ID] = true
			p.LaterVersions = append(p.LaterVersions, toFact(r))
		}
	}
}

func (b *Builder) changes(ctx context.Context, orgID uuid.UUID, since time.Time, p *Packet) {
	recs, err := b.src.ListChangedSince(ctx, orgID, since, 200)
	if err != nil {
		return
	}
	byID := map[uuid.UUID]*domain.MemoryRecord{}
	for _, r := range recs {
		byID[r.ID] = r
	}
	seenText := map[string]bool{}
	for _, r := range recs {
		if len(p.Intent.Terms) > 0 && !matches(r, p.Intent.Terms) {
			continue
		}
		// The same fact captured twice is one change.
		if t := strings.TrimRight(strings.ToLower(strings.TrimSpace(FactText(r.Value))), ".!? "); seenText[t] && r.Supersedes == nil {
			continue
		} else {
			seenText[t] = true
		}
		switch {
		case r.SupersededBy != nil:
			continue // shown as the "previous" of its replacement
		case !r.ValidFrom.Before(since) && r.Supersedes != nil:
			c := Change{Kind: "replaced", Fact: toFact(r)}
			if prev, ok := byID[*r.Supersedes]; ok {
				pf := toFact(prev)
				c.Previous = &pf
			}
			p.Changes = append(p.Changes, c)
		case !r.ValidFrom.Before(since):
			p.Changes = append(p.Changes, Change{Kind: "added", Fact: toFact(r)})
		case r.ValidUntil != nil:
			p.Changes = append(p.Changes, Change{Kind: "ended", Fact: toFact(r)})
		}
	}
	// Replacements and endings are what "what changed" is really about;
	// list them before plain additions, newest first within each kind.
	rank := map[string]int{"replaced": 0, "ended": 1, "added": 2}
	sort.SliceStable(p.Changes, func(i, j int) bool { return rank[p.Changes[i].Kind] < rank[p.Changes[j].Kind] })
	if len(p.Changes) > maxChanges {
		p.MoreChanges = len(p.Changes) - maxChanges
		p.Changes = p.Changes[:maxChanges]
	}
}

func (b *Builder) decisions(ctx context.Context, orgID uuid.UUID, now time.Time, p *Packet) {
	all, err := b.src.ListDecisions(ctx, orgID)
	if err != nil {
		return
	}
	type scored struct {
		d     *domain.DecisionMemory
		score int
	}
	// Relationship expansion (docs 06 §3): a decision about "the annual
	// discount" is related to a question about pricing when the packet's
	// facts link the two. Words from those facts count, but less than the
	// question's own terms.
	related := relatedTerms(p, p.Intent.Terms)
	var hits []scored
	for _, d := range all {
		if p.Intent.AsOf != nil && d.DecidedAt.After(*p.Intent.AsOf) {
			continue // not yet decided at the time asked about
		}
		if p.Intent.Kind == IntentChanges && d.DecidedAt.Before(*p.Intent.Since) {
			continue
		}
		text := strings.ToLower(d.DecisionName + " " + d.Description + " " + d.Rationale)
		score := 0
		for _, t := range p.Intent.Terms {
			if strings.Contains(text, t) {
				score += 2
			}
		}
		for _, t := range related {
			if strings.Contains(text, t) {
				score++
			}
		}
		if score == 1 && len(p.Intent.Terms) > 0 {
			score = 0 // a single borrowed word is too weak a link
		}
		if score == 0 && !(p.Intent.Kind == IntentChanges && len(p.Intent.Terms) == 0) {
			continue
		}
		hits = append(hits, scored{d, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].d.DecidedAt.After(hits[j].d.DecidedAt)
	})
	for i, h := range hits {
		if i == maxDecisions {
			break
		}
		p.Decisions = append(p.Decisions, toDecision(h.d))
	}
}

// relatedTerms are significant words from the packet's facts and changes
// that aren't already question terms.
func relatedTerms(p *Packet, own []string) []string {
	skip := map[string]bool{}
	for _, t := range own {
		skip[t] = true
	}
	var texts []string
	for _, f := range p.Facts {
		texts = append(texts, f.Text)
	}
	for _, c := range p.Changes {
		texts = append(texts, c.Fact.Text)
	}
	var out []string
	for _, w := range terms(strings.ToLower(strings.Join(texts, " "))) {
		if !skip[w] && len(w) > 3 {
			out = append(out, w)
		}
	}
	return out
}

func matches(r *domain.MemoryRecord, terms []string) bool {
	if len(terms) == 0 {
		return false
	}
	text := strings.ToLower(domain.BaseKey(r.Key) + " " + string(r.Value))
	for _, t := range terms {
		if strings.Contains(text, t) {
			return true
		}
	}
	return false
}

func isConflict(r *domain.MemoryRecord) bool {
	return r.Verification == domain.VerificationDisputed || r.Status == domain.StatusContested
}

func toFact(r *domain.MemoryRecord) Fact {
	kind := "fact"
	switch {
	case strings.HasPrefix(r.Key, "correction:"):
		kind = "correction"
	case strings.HasPrefix(r.Key, "qa:"):
		kind = "previous_answer"
	}
	verification := r.Verification
	if verification == "" {
		verification = domain.VerificationUnverified
	}
	return Fact{
		ID: r.ID, Key: domain.BaseKey(r.Key), Text: FactText(r.Value), Status: string(r.Status),
		ValidFrom: r.ValidFrom, ValidUntil: r.ValidUntil, ObservedAt: r.ObservedAt, SupersededBy: r.SupersededBy,
		Verification: verification, Confidence: r.Confidence, Source: r.Source, Private: r.IsPrivate(), Kind: kind,
	}
}

func toDecision(d *domain.DecisionMemory) Decision {
	var rejected []string
	for _, a := range d.RejectedAlternatives {
		rejected = append(rejected, a.Name)
	}
	return Decision{
		ID: d.ID, Name: d.DecisionName, Description: d.Description, Rationale: d.Rationale, Rejected: rejected,
		DecidedAt: d.DecidedAt, Status: d.Status, SourceType: d.SourceType, SourceID: d.SourceID, EvidenceRefs: d.EvidenceRefs,
	}
}

// FactText renders a memory value as one readable line.
func FactText(raw json.RawMessage) string {
	var corr struct {
		Question   string `json:"question"`
		Correction string `json:"correction"`
	}
	if json.Unmarshal(raw, &corr) == nil && corr.Correction != "" {
		return "Correction for “" + corr.Question + "”: " + corr.Correction
	}
	var qa struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}
	if json.Unmarshal(raw, &qa) == nil && qa.Question != "" {
		return "Previously asked “" + qa.Question + "” → " + truncate(qa.Answer, 300)
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) == nil {
		for _, k := range []string{"text", "decision", "summary", "digest", "content", "value", "title"} {
			if v, ok := obj[k].(string); ok && v != "" {
				return truncate(v, 400)
			}
		}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return truncate(s, 400)
	}
	return truncate(string(raw), 400)
}

func truncate(s string, n int) string {
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// sortFacts puts corrections first, then the newest facts.
func sortFacts(fs []Fact) {
	sort.SliceStable(fs, func(i, j int) bool {
		ci, cj := fs[i].Kind == "correction", fs[j].Kind == "correction"
		if ci != cj {
			return ci
		}
		return fs[i].ValidFrom.After(fs[j].ValidFrom)
	})
}

func capFacts(fs []Fact, n int) []Fact {
	if len(fs) > n {
		return fs[:n]
	}
	return fs
}
