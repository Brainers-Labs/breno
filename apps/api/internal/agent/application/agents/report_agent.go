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
	"company-brain/api/internal/infrastructure/storage"
	"github.com/google/uuid"
)

// ReportAgent is the first "agent that produces a file" rather than just
// text: it retrieves grounded evidence via the same Retrievers SearchAgent
// uses, asks the LLM to draft a structured report STRICTLY from that
// evidence, then renders the result as a real, downloadable .docx via
// docgen. Retrieval still gates what the model is allowed to write — the
// generation step is purely mechanical (structured text -> real file bytes).
type ReportAgent struct {
	BaseAgent
	retrievers []Retriever
	storage    storage.Storage
}

func NewReportAgent(resolver LLMResolver, store storage.Storage, retrievers ...Retriever) *ReportAgent {
	return &ReportAgent{
		BaseAgent: newBase(
			"ReportAgent",
			"Report Writer",
			"You write a structured report STRICTLY from the EVIDENCE provided. Never invent facts, names, or numbers "+
				"not present in the evidence. Respond with ONLY JSON: "+
				`{"title": string, "sections": [{"heading": string, "body": string}]}. `+
				"If the evidence is insufficient to cover part of the goal, say so plainly within that section's body "+
				"rather than fabricating content. Keep it well-organized and concise.",
			resolver, 1400, 0.2, true,
		),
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

func (a *ReportAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	start := time.Now()

	var evidence strings.Builder
	for _, r := range a.retrievers {
		if s, err := r.Gather(ctx, task.OrgID, task.Goal, 10); err == nil && strings.TrimSpace(s) != "" {
			evidence.WriteString(strings.ToUpper(r.Name()) + ":\n" + s + "\n")
		}
	}

	var prompt string
	if evidence.Len() == 0 {
		prompt = "No organizational evidence was found for this goal.\n\nGOAL: " + task.Goal +
			"\n\nRespond with the JSON shape, with a single section whose body states plainly that nothing relevant " +
			"was found in the saved knowledge, rather than inventing content."
	} else {
		prompt = "Write the report described in GOAL using ONLY the EVIDENCE below. Cite specifics from it.\n\n" +
			"EVIDENCE:\n" + evidence.String() + "\nGOAL: " + task.Goal
	}

	genResult, err := a.generate(ctx, task, prompt)
	if err != nil {
		return nil, err
	}
	if genResult.Status != domain.StatusSucceeded {
		return genResult, nil
	}

	var genOut struct {
		Result string          `json:"result"`
		Trace  json.RawMessage `json:"trace"`
	}
	if jsonErr := json.Unmarshal(genResult.Outputs, &genOut); jsonErr != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "malformed generation output: " + jsonErr.Error(), DurationMS: genResult.DurationMS}, nil
	}

	var draft reportDraft
	cleaned := stripJSONFence(genOut.Result)
	if jsonErr := json.Unmarshal([]byte(cleaned), &draft); jsonErr != nil || strings.TrimSpace(draft.Title) == "" {
		preview := cleaned
		if len(preview) > 300 {
			preview = preview[:300] + "…"
		}
		msg := "model did not return a valid report structure"
		if jsonErr != nil {
			msg += ": " + jsonErr.Error()
		}
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: msg + " (raw: " + preview + ")", DurationMS: genResult.DurationMS}, nil
	}

	docSections := make([]docgen.Section, len(draft.Sections))
	for i, s := range draft.Sections {
		docSections[i] = docgen.Section{Heading: s.Heading, Body: s.Body}
	}

	format := detectRequestedFormat(task.Goal)
	var fileBytes []byte
	switch format {
	case "pdf":
		fileBytes, err = docgen.GenerateReportPDF(draft.Title, docSections)
	case "xlsx":
		fileBytes, err = docgen.GenerateReportXLSX(draft.Title, docSections)
	default:
		fileBytes, err = docgen.GenerateReportDocx(draft.Title, docSections)
	}
	if err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: format + " generation failed: " + err.Error(), DurationMS: genResult.DurationMS}, nil
	}

	filename := sanitizeFilename(draft.Title) + "." + format
	storagePath := storage.GenerateDatedPath(filename, uuid.New().String())
	if _, err := a.storage.Save(ctx, storagePath, bytes.NewReader(fileBytes)); err != nil {
		return &domain.TaskResult{Status: domain.StatusFailed, ErrorMsg: "failed to save generated file: " + err.Error(), DurationMS: genResult.DurationMS}, nil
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
		"trace":        genOut.Trace,
	})

	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    out,
		DurationMS: int(time.Since(start).Milliseconds()),
		Cost:       genResult.Cost,
	}, nil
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
