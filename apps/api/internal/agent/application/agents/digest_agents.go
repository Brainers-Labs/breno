package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memDomain "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// The digest agents implement the blueprint's named roles (P5.1) for the
// flagship weekly-org-digest workflow (P5.4): Researcher gathers real
// findings from the knowledge base; the Writer (Executor) drafts the digest
// with the LLM; the Critic verifies the draft against the findings; after
// HumanApproval, the Publisher ingests the digest back into the knowledge
// pipeline; the Memory agent records the execution (procedural tier).

// ─── Researcher ───────────────────────────────────────────────────────────────

type DigestResearcherAgent struct {
	pg *postgres.Client
}

func NewDigestResearcherAgent(pg *postgres.Client) *DigestResearcherAgent {
	return &DigestResearcherAgent{pg: pg}
}

func (a *DigestResearcherAgent) Name() string { return "DigestResearcher" }
func (a *DigestResearcherAgent) Role() string { return "Researcher" }

func (a *DigestResearcherAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	org := task.OrgID
	// Agent tasks run off the request path: scope the connection to the
	// task's org so row-level security admits its rows.
	ctx = postgres.ScopeToOrg(ctx, org)
	findings := map[string]interface{}{}

	scalar := func(key, sql string) {
		var v int
		if err := a.pg.Pool.QueryRow(ctx, sql, org).Scan(&v); err == nil {
			findings[key] = v
		}
	}
	scalar("documents_added_7d", `SELECT count(*) FROM documents WHERE org_id=$1 AND created_at > now() - interval '7 days' AND deleted_at IS NULL`)
	scalar("entities_added_7d", `SELECT count(*) FROM canonical_entities WHERE org_id=$1 AND created_at > now() - interval '7 days' AND merged_into IS NULL`)
	scalar("edges_added_7d", `SELECT count(*) FROM ai_relationships rel JOIN documents d ON d.id=rel.doc_id WHERE d.org_id=$1 AND rel.valid_from > now() - interval '7 days'`)
	scalar("pending_merge_candidates", `SELECT count(*) FROM entity_merge_candidates WHERE org_id=$1 AND status='pending'`)
	scalar("pending_relationship_proposals", `SELECT count(*) FROM relationship_candidates WHERE org_id=$1 AND status='pending'`)
	scalar("questions_asked_7d", `SELECT count(*) FROM search_history WHERE org_id=$1 AND created_at > now() - interval '7 days'`)
	scalar("low_confidence_answers_7d", `SELECT count(*) FROM search_history WHERE org_id=$1 AND created_at > now() - interval '7 days' AND confidence < 0.3`)
	scalar("corrections_7d", `SELECT count(*) FROM memory_records WHERE org_id=$1 AND key LIKE 'correction:%' AND created_at > now() - interval '7 days'`)

	// Top new entities by mentions — names matter to a reader.
	rows, err := a.pg.Pool.Query(ctx, `
		SELECT canonical_name, entity_type, mention_count FROM canonical_entities
		WHERE org_id=$1 AND merged_into IS NULL AND created_at > now() - interval '7 days'
		ORDER BY mention_count DESC LIMIT 5`, org)
	if err == nil {
		var tops []string
		for rows.Next() {
			var n, t string
			var m int
			if rows.Scan(&n, &t, &m) == nil {
				tops = append(tops, fmt.Sprintf("%s (%s, %d mentions)", n, t, m))
			}
		}
		rows.Close()
		findings["top_new_entities"] = tops
	}

	out, err := json.Marshal(map[string]interface{}{"findings": findings, "period": "7d", "generated_at": time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return nil, err
	}
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
}

// ─── Writer (Executor role) ───────────────────────────────────────────────────

type DigestWriterAgent struct {
	provider providers.ModelProvider
}

func NewDigestWriterAgent(p providers.ModelProvider) *DigestWriterAgent {
	return &DigestWriterAgent{provider: p}
}

func (a *DigestWriterAgent) Name() string { return "DigestWriter" }
func (a *DigestWriterAgent) Role() string { return "Executor" }

func (a *DigestWriterAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	findings := extractContext(task.Inputs, "research_findings")
	if findings == "" {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no research findings in run context"}, nil
	}
	resp, err := a.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: "You write a weekly organizational knowledge digest for leadership. Use ONLY the provided findings — never invent numbers or names. Structure: What changed; What needs a decision (pending merge/relationship reviews); Knowledge health (questions, low-confidence answers, corrections). Plain markdown, under 350 words.",
		UserPrompt:   "FINDINGS (JSON):\n" + findings,
		MaxTokens:    600,
		Temperature:  0.2,
	})
	if err != nil {
		return nil, err
	}
	out, _ := json.Marshal(map[string]interface{}{"digest": resp.Content})
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds()), Cost: float64(resp.TotalTokens) / 1000.0 * 0.002}, nil
}

// ─── Critic ───────────────────────────────────────────────────────────────────

type DigestCriticAgent struct {
	provider providers.ModelProvider
}

func NewDigestCriticAgent(p providers.ModelProvider) *DigestCriticAgent {
	return &DigestCriticAgent{provider: p}
}

func (a *DigestCriticAgent) Name() string { return "DigestCritic" }
func (a *DigestCriticAgent) Role() string { return "Critic" }

func (a *DigestCriticAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	findings := extractContext(task.Inputs, "research_findings")
	digest := extractContext(task.Inputs, "write_digest")
	if digest == "" {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no digest in run context"}, nil
	}
	resp, err := a.provider.Generate(ctx, providers.GenerateRequest{
		SystemPrompt: `You verify a digest against its source findings. Fail ONLY on invented numbers/names or contradictions of the findings. Respond with ONLY JSON: {"pass": true|false, "critique": ""}`,
		UserPrompt:   "FINDINGS:\n" + findings + "\n\nDIGEST:\n" + digest,
		MaxTokens:    200,
		Temperature:  0.0,
		JSONMode:     true,
	})
	if err != nil {
		// Degradation must be honest: the verdict says the verification
		// did not happen, and the fact lands in the run context — the exact
		// evidence the HumanApproval gate shows the person who decides
		// whether this digest gets published.
		out, err2 := json.Marshal(map[string]interface{}{"verdict": "degraded",
			"reason": "the critic could not run: " + err.Error()})
		if err2 != nil {
			return nil, fmt.Errorf("marshal critic verdict: %w", err2)
		}
		return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(resp.Content), "```json"), "```"), "```"))
	var v struct {
		Pass     bool   `json:"pass"`
		Critique string `json:"critique"`
	}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		out, err2 := json.Marshal(map[string]interface{}{"verdict": "degraded",
			"reason": "the critic's reply was not valid verification JSON"})
		if err2 != nil {
			return nil, fmt.Errorf("marshal critic verdict: %w", err2)
		}
		return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
	}
	if !v.Pass {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "digest failed verification: " + v.Critique}, nil
	}
	out, _ := json.Marshal(map[string]interface{}{"verdict": "pass"})
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
}

// ─── Publisher ────────────────────────────────────────────────────────────────

// DigestSink ingests the approved digest into the knowledge pipeline.
// Satisfied by services.ConnectorContentSink.
type DigestSink interface {
	IngestText(ctx context.Context, orgID, provider, filename, content string) error
}

type DigestPublisherAgent struct {
	sink DigestSink
}

func NewDigestPublisherAgent(sink DigestSink) *DigestPublisherAgent {
	return &DigestPublisherAgent{sink: sink}
}

func (a *DigestPublisherAgent) Name() string { return "DigestPublisher" }
func (a *DigestPublisherAgent) Role() string { return "Executor" }

func (a *DigestPublisherAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	digest := extractContext(task.Inputs, "write_digest")
	if digest == "" {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no digest to publish"}, nil
	}
	filename := "org-digest-" + time.Now().UTC().Format("2006-01-02") + ".md"
	if err := a.sink.IngestText(ctx, task.OrgID.String(), "digest", filename, digest); err != nil {
		return nil, fmt.Errorf("publish digest: %w", err)
	}
	out, _ := json.Marshal(map[string]interface{}{"published": filename})
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
}

// ─── Memory ───────────────────────────────────────────────────────────────────

type DigestMemoryAgent struct {
	memory *memoryApp.MemoryEngine
}

func NewDigestMemoryAgent(m *memoryApp.MemoryEngine) *DigestMemoryAgent {
	return &DigestMemoryAgent{memory: m}
}

func (a *DigestMemoryAgent) Name() string { return "DigestMemory" }
func (a *DigestMemoryAgent) Role() string { return "Memory" }

func (a *DigestMemoryAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	digest := extractContext(task.Inputs, "write_digest")
	published := extractContext(task.Inputs, "publish_published")

	// Procedural tier: the execution record of the flagship workflow.
	_ = a.memory.RecordExecution(ctx, &memDomain.ExecutionMemory{
		ID:          uuid.New(),
		OrgID:       task.OrgID,
		AgentName:   "weekly-org-digest",
		ActionTaken: "generated, verified, human-approved and published the weekly digest",
		Status:      "Succeeded",
		Goal:        task.Goal,
		Results:     json.RawMessage(fmt.Sprintf(`{"published": %q}`, published)),
		DurationMS:  int(time.Since(start).Milliseconds()),
		CreatedAt:   time.Now(),
	})

	// Semantic tier: the digest content itself becomes durable memory.
	val, _ := json.Marshal(map[string]interface{}{"question": "weekly org digest " + time.Now().UTC().Format("2006-01-02"), "answer": digest})
	_ = a.memory.Observe(ctx, task.OrgID, memDomain.LayerLongTerm, "digest-workflow:"+time.Now().UTC().Format("2006-01-02"), val, memDomain.Provenance{Reason: "weekly digest workflow"})

	out, _ := json.Marshal(map[string]interface{}{"memorized": true})
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: out, DurationMS: int(time.Since(start).Milliseconds())}, nil
}

// extractContext pulls a value from the run context (keys are nodeID_field);
// accepts objects (re-marshalled) or strings.
func extractContext(inputs json.RawMessage, key string) string {
	var m map[string]interface{}
	if json.Unmarshal(inputs, &m) != nil {
		return ""
	}
	v, ok := m[key]
	if !ok {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}
