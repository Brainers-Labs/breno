package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"company-brain/api/internal/agent/application/tools/docgen"
	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/storage"
	"github.com/google/uuid"
)

// maxResearchTurns bounds the research loop: the model gets this many LLM
// calls total to either request another search or commit to a final report.
// The last turn is forced final regardless of what the model asks for, so a
// task always terminates in a bounded number of calls rather than looping
// indefinitely on an agent that keeps asking for "just one more search."
const maxResearchTurns = 3

// ReportAgent is the first "agent that produces a file" rather than just
// text, and the first with a real multi-turn tool-calling loop rather than
// one fixed prompt-in-answer-out call: it starts with the same grounding
// retrieval SearchAgent uses, then — up to maxResearchTurns — the model
// itself decides whether that's enough to write from or whether it should
// call search_knowledge again with a more targeted query before committing
// to a final report. Retrieval still gates what the model is allowed to
// write at every turn; only the final, evidence-gated draft gets rendered
// into a real file (docx/pdf/xlsx, chosen from the goal's own wording) via
// docgen and saved through the existing Storage driver.
type ReportAgent struct {
	BaseAgent
	retrievers []Retriever
	storage    storage.Storage
}

func NewReportAgent(resolver LLMResolver, store storage.Storage, retrievers ...Retriever) *ReportAgent {
	return &ReportAgent{
		// The systemPrompt passed here is BaseAgent's single-shot plumbing,
		// unused by ReportAgent — the research loop below builds its own
		// per-turn system prompt (researchSystemPrompt) instead, since it
		// needs to describe the available tools and the current turn/budget.
		// newBase still gives Name()/Role() and holds the resolver.
		BaseAgent:  newBase("ReportAgent", "Report Writer", "", resolver, 900, 0.2, true),
		retrievers: retrievers,
		storage:    store,
	}
}

type reportSection struct {
	Heading string `json:"heading"`
	Body    string `json:"body"`
}

type reportDraft struct {
	Title    string          `json:"title"`
	Sections []reportSection `json:"sections"`
}

// agentStep is the single JSON shape the model responds with each research
// turn — either a tool call (tool/args populated) or a final report
// (title/sections populated). One flat struct rather than two variants
// keeps the parsing (and the prompt describing it) simple.
type agentStep struct {
	Action   string          `json:"action"` // "tool" | "final"
	Tool     string          `json:"tool,omitempty"`
	Args     json.RawMessage `json:"args,omitempty"`
	Title    string          `json:"title,omitempty"`
	Sections []reportSection `json:"sections,omitempty"`
}

func (a *ReportAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()
	if a.resolver == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "no LLM resolver configured"}, nil
	}
	provider := a.resolver.For(ctx, task.OrgID, a.Name())
	tools := []reportTool{newSearchKnowledgeTool(a.retrievers)}

	var transcript strings.Builder
	fmt.Fprintf(&transcript, "GOAL: %s\n\n", task.Goal)
	if initial := gatherEvidence(ctx, a.retrievers, task.OrgID, task.Goal); initial != "" {
		fmt.Fprintf(&transcript, "INITIAL EVIDENCE:\n%s\n", initial)
	} else {
		transcript.WriteString("INITIAL EVIDENCE: none found.\n")
	}

	var (
		draft       *reportDraft
		totalTokens int
	)
	for turn := 0; turn < maxResearchTurns; turn++ {
		forcingFinal := turn == maxResearchTurns-1
		userPrompt := transcript.String()
		if forcingFinal {
			userPrompt += "\n\nThis is your final turn. Respond with action \"final\" now, using whatever evidence you have gathered."
		}

		resp, err := provider.Generate(ctx, providers.GenerateRequest{
			SystemPrompt: researchSystemPrompt(tools),
			UserPrompt:   userPrompt,
			MaxTokens:    900,
			Temperature:  0.2,
			JSONMode:     true,
		})
		if err != nil {
			return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: err.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
		}
		totalTokens += resp.TotalTokens

		var step agentStep
		cleaned := stripJSONFence(resp.Content)
		if jsonErr := json.Unmarshal([]byte(cleaned), &step); jsonErr != nil {
			if forcingFinal {
				return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "model did not return a valid step on the final turn: " + jsonErr.Error() + " (raw: " + truncate(cleaned, 300) + ")", DurationMS: int(time.Since(start).Milliseconds())}, nil
			}
			transcript.WriteString("\n\n(Your last response wasn't valid JSON. Respond with exactly the JSON shape described in the instructions.)\n")
			continue
		}

		if step.Action == "final" || forcingFinal {
			if strings.TrimSpace(step.Title) == "" {
				if forcingFinal {
					return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "model did not return a valid report structure on the final turn (raw: " + truncate(cleaned, 300) + ")", DurationMS: int(time.Since(start).Milliseconds())}, nil
				}
				transcript.WriteString("\n\n(A final report needs a non-empty title and sections — try again.)\n")
				continue
			}
			draft = &reportDraft{Title: step.Title, Sections: step.Sections}
			break
		}

		tool := findReportTool(tools, step.Tool)
		if tool == nil {
			fmt.Fprintf(&transcript, "\n\nYou requested unknown tool %q. Available tools: %s\n", step.Tool, toolNames(tools))
			continue
		}
		query := extractQueryArg(step.Args)
		result := tool.run(ctx, task.OrgID, query)
		fmt.Fprintf(&transcript, "\n\nACTION: called %s(query=%q)\nOBSERVATION:\n%s\n", tool.name, query, result)
	}

	if draft == nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "research loop ended without a final report", DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	docSections := make([]docgen.Section, len(draft.Sections))
	for i, s := range draft.Sections {
		docSections[i] = docgen.Section{Heading: s.Heading, Body: s.Body}
	}

	format := detectRequestedFormat(task.Goal)
	var fileBytes []byte
	var genErr error
	switch format {
	case "pdf":
		fileBytes, genErr = docgen.GenerateReportPDF(draft.Title, docSections)
	case "xlsx":
		fileBytes, genErr = docgen.GenerateReportXLSX(draft.Title, docSections)
	default:
		fileBytes, genErr = docgen.GenerateReportDocx(draft.Title, docSections)
	}
	if genErr != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: format + " generation failed: " + genErr.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	filename := sanitizeFilename(draft.Title) + "." + format
	storagePath := storage.GenerateDatedPath(filename, uuid.New().String())
	if _, err := a.storage.Save(ctx, storagePath, bytes.NewReader(fileBytes)); err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "failed to save generated file: " + err.Error(), DurationMS: int(time.Since(start).Milliseconds())}, nil
	}

	// storage_path is an internal detail (not a secret — the download route
	// re-checks org ownership independently of it) but is only ever consumed
	// server-side by DownloadTaskFile; the frontend uses file_name/file_type
	// to render the download link and never needs to read this field itself.
	out, _ := json.Marshal(map[string]interface{}{
		"result":       fmt.Sprintf("Generated report %q with %d section(s).", draft.Title, len(draft.Sections)),
		"file_name":    filename,
		"storage_path": storagePath,
		"file_type":    format,
	})

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    out,
		DurationMS: int(time.Since(start).Milliseconds()),
		Cost:       float64(totalTokens) / 1000.0 * 0.002,
	}, nil
}

// gatherEvidence runs every retriever against query and concatenates
// whatever they find, labeled by retriever name — the same shape SearchAgent
// builds its grounding context from.
func gatherEvidence(ctx context.Context, retrievers []Retriever, orgID uuid.UUID, query string) string {
	var b strings.Builder
	for _, r := range retrievers {
		if s, err := r.Gather(ctx, orgID, query, 10); err == nil && strings.TrimSpace(s) != "" {
			b.WriteString(strings.ToUpper(r.Name()) + ":\n" + s + "\n")
		}
	}
	return b.String()
}

// reportTool is a narrower tool contract than the general-purpose Tool
// interface in base.go: every tool this research loop currently exposes
// takes one "query" string and returns text, so a generic json.RawMessage
// args/result contract would just be indirection with no present benefit.
type reportTool struct {
	name        string
	description string
	run         func(ctx context.Context, orgID uuid.UUID, query string) string
}

// newSearchKnowledgeTool lets the model re-run retrieval with a query of its
// own choosing — sharper or differently worded than the goal text itself —
// when the initial evidence gathered from the goal isn't enough.
func newSearchKnowledgeTool(retrievers []Retriever) reportTool {
	return reportTool{
		name:        "search_knowledge",
		description: `Search the organization's saved documents and knowledge graph with a refined query. args: {"query": string}`,
		run: func(ctx context.Context, orgID uuid.UUID, query string) string {
			if strings.TrimSpace(query) == "" {
				return "No query provided."
			}
			if result := gatherEvidence(ctx, retrievers, orgID, query); result != "" {
				return result
			}
			return "No results found for this query."
		},
	}
}

func findReportTool(tools []reportTool, name string) *reportTool {
	for i := range tools {
		if tools[i].name == name {
			return &tools[i]
		}
	}
	return nil
}

func toolNames(tools []reportTool) string {
	names := make([]string, len(tools))
	for i, t := range tools {
		names[i] = t.name
	}
	return strings.Join(names, ", ")
}

// extractQueryArg pulls {"query": "..."} out of a tool call's args. A
// missing or malformed args value just yields an empty query — the tool
// itself reports "no query provided" rather than this failing the turn.
func extractQueryArg(args json.RawMessage) string {
	var parsed struct {
		Query string `json:"query"`
	}
	_ = json.Unmarshal(args, &parsed)
	return parsed.Query
}

// researchSystemPrompt describes the tool-calling contract for this turn:
// call a tool for more evidence, or commit to a final report. Rebuilt per
// call (not a fixed BaseAgent.systemPrompt) since it needs to name the
// actual tools available.
func researchSystemPrompt(tools []reportTool) string {
	var toolDocs strings.Builder
	for _, t := range tools {
		fmt.Fprintf(&toolDocs, "- %s: %s\n", t.name, t.description)
	}
	return "You are researching an organization's saved knowledge to write a report. " +
		"You may call a tool to gather more specific evidence before writing, or finish once you have enough. " +
		"Never invent facts, names, or numbers not present in the evidence gathered so far — if it's insufficient " +
		"to cover part of the goal, say so plainly in that section's body rather than fabricating content.\n\n" +
		"Available tools:\n" + toolDocs.String() +
		"\nRespond with ONLY JSON, one of:\n" +
		`1. {"action": "tool", "tool": string, "args": {...}} — call a tool for more evidence.` + "\n" +
		`2. {"action": "final", "title": string, "sections": [{"heading": string, "body": string}]} — write the final report strictly from the evidence gathered so far.` + "\n\n" +
		"You have a limited number of turns — don't search more than necessary; finish once you have enough to answer the goal."
}

// stripJSONFence removes a ```json ... ``` (or bare ```) code fence some
// models wrap JSON-mode output in despite being asked for raw JSON — mirrors
// the same defensive unwrap DigestCriticAgent already applies.
func stripJSONFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// detectRequestedFormat reads the file format straight out of the goal's own
// wording ("...as a PDF", "...in Excel") — the goal is already the only
// input the Agents page collects, so this is the natural place for a format
// preference to live rather than adding a second form field. Defaults to
// .docx, the most general-purpose format, when nothing is mentioned.
func detectRequestedFormat(goal string) string {
	g := strings.ToLower(goal)
	switch {
	case strings.Contains(g, "pdf"):
		return "pdf"
	case strings.Contains(g, "excel"), strings.Contains(g, "xlsx"), strings.Contains(g, "spreadsheet"):
		return "xlsx"
	default:
		return "docx"
	}
}

var unsafeFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9 _-]+`)

// sanitizeFilename turns a model-generated title into a safe base filename:
// strips path separators and other unsafe characters, collapses whitespace,
// and caps length so a runaway title can't produce an unwieldy path.
func sanitizeFilename(title string) string {
	clean := unsafeFilenameChars.ReplaceAllString(title, "")
	clean = strings.Join(strings.Fields(clean), " ")
	clean = strings.TrimSpace(clean)
	if clean == "" {
		clean = "report"
	}
	if len(clean) > 80 {
		clean = strings.TrimSpace(clean[:80])
	}
	return strings.ReplaceAll(clean, " ", "-")
}
