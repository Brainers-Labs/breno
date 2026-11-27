package meetings

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"company-brain/api/internal/ai/prompts"
	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

var (
	// ErrMeetingNotReady: the meeting has no transcript yet (still being
	// transcribed) or its processing failed.
	ErrMeetingNotReady = errors.New("the meeting has no transcript to analyse yet")
	// ErrNoAnalysis: no analysis has been run for the meeting.
	ErrNoAnalysis = errors.New("no analysis for this meeting")
)

const (
	// analysisStaleAfter is how long a "running" analysis is trusted. The server
	// may have restarted under it; after this the analysis reads as failed and
	// may be started again.
	analysisStaleAfter = 25 * time.Minute
	// analysisTimeout bounds one analysis run.
	analysisTimeout = 20 * time.Minute
	// analysisConcurrency is how many windows are sent to the model at once.
	analysisConcurrency = 3
)

// Analysis is a meeting's analysis as shown to people.
type Analysis struct {
	MeetingID     string         `json:"meeting_id"`
	MeetingTitle  string         `json:"meeting_title"`
	MeetingDate   string         `json:"meeting_date"`
	Status        string         `json:"status"` // running | completed | failed
	Error         string         `json:"error,omitempty"`
	Note          string         `json:"note,omitempty"`
	WindowsTotal  int            `json:"windows_total"`
	WindowsFailed int            `json:"windows_failed"`
	Model         string         `json:"model,omitempty"`
	StartedAt     time.Time      `json:"started_at"`
	CompletedAt   *time.Time     `json:"completed_at,omitempty"`
	Counts        map[string]int `json:"counts"`
	Findings      []Finding      `json:"findings"`
	// Lines is the transcript as the citations number it (line 1 is Lines[0]).
	Lines []string `json:"lines"`
}

// SetAutoAnalysis makes every new meeting get analysed as soon as it has a
// transcript. Off by default so tests and tools that create meetings do not
// start background work.
func (s *Service) SetAutoAnalysis(on bool) { s.autoAnalysis = on }

// runningAnalyses stops two runs for one meeting at once inside this process.
var runningAnalyses sync.Map

// StartAnalysis begins analysing a meeting in the background and returns at
// once. Starting again while a run is in progress returns that run; starting
// after a finished or failed run replaces its findings.
func (s *Service) StartAnalysis(ctx context.Context, orgID, meetingID uuid.UUID) (*Analysis, error) {
	var title, transcript, status string
	var created time.Time
	var heldOn *time.Time
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT title, transcript, status, created_at, held_on
		FROM meetings WHERE id = $1 AND org_id = $2`, meetingID, orgID).
		Scan(&title, &transcript, &status, &created, &heldOn)
	if err != nil {
		return nil, ErrMeetingNotFound
	}
	if status != "ready" || strings.TrimSpace(transcript) == "" {
		return nil, ErrMeetingNotReady
	}
	if s.provider == nil {
		return nil, errors.New("no model provider is configured to analyse meetings")
	}

	if _, busy := runningAnalyses.LoadOrStore(meetingID, struct{}{}); busy {
		return s.GetAnalysis(ctx, orgID, meetingID)
	}
	// Claim the row. A run that is genuinely in progress (started recently, by
	// any process) is left alone.
	tag, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO meeting_analyses (meeting_id, org_id, status, model, prompt_version)
		VALUES ($1, $2, 'running', $3, $4)
		ON CONFLICT (meeting_id) DO UPDATE
		   SET status = 'running', error = NULL, started_at = CURRENT_TIMESTAMP, completed_at = NULL,
		       windows_total = 0, windows_failed = 0, model = EXCLUDED.model, prompt_version = EXCLUDED.prompt_version
		 WHERE meeting_analyses.status <> 'running'
		    OR meeting_analyses.started_at < CURRENT_TIMESTAMP - make_interval(secs => $5)`,
		meetingID, orgID, s.provider.Name(), prompts.MeetingAnalysisVersion, analysisStaleAfter.Seconds())
	if err != nil {
		runningAnalyses.Delete(meetingID)
		return nil, fmt.Errorf("start analysis: %w", err)
	}
	if tag.RowsAffected() == 0 {
		runningAnalyses.Delete(meetingID)
		return s.GetAnalysis(ctx, orgID, meetingID)
	}

	date := created
	if heldOn != nil {
		date = *heldOn
	}
	bg, cancel := context.WithTimeout(postgres.WithOrgID(context.WithoutCancel(ctx), orgID), analysisTimeout) // #nosec G118 -- detached background work intentionally outlives the request
	go func() {
		defer cancel()
		defer runningAnalyses.Delete(meetingID)
		s.runAnalysis(bg, orgID, meetingID, title, date.Format("2006-01-02"), transcript)
	}()
	return s.GetAnalysis(ctx, orgID, meetingID)
}

func (s *Service) runAnalysis(ctx context.Context, orgID, meetingID uuid.UUID, title, date, transcript string) {
	lines := SegmentTranscript(transcript)
	mt := newMatcher(lines)
	minutes := LineMinutes(lines)
	windows, truncated := splitWindows(lines)

	type result struct {
		findings []Finding
		err      error
	}
	results := make([]result, len(windows))
	sem := make(chan struct{}, analysisConcurrency)
	var wg sync.WaitGroup
	for i, w := range windows {
		wg.Add(1)
		go func(i int, w window) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				results[i].err = ctx.Err()
				return
			}
			results[i].findings, results[i].err = s.analyseWindow(ctx, title, date, lines, w, mt, minutes)
		}(i, w)
	}
	wg.Wait()

	var all []Finding
	failed := 0
	var lastErr error
	for _, r := range results {
		if r.err != nil {
			failed++
			lastErr = r.err
			continue
		}
		all = append(all, r.findings...)
	}
	merged := mergeFindings(all)

	if failed == len(windows) && len(windows) > 0 {
		s.finishAnalysis(ctx, orgID, meetingID, "failed", describeErr(lastErr), len(windows), failed, nil)
		slog.Warn("meeting analysis failed", "meeting_id", meetingID, "error", lastErr)
		return
	}
	note := ""
	if truncated {
		note = fmt.Sprintf("The transcript is very long: the first %d sections were analysed.", len(windows))
	}
	if failed > 0 {
		note = strings.TrimSpace(note + fmt.Sprintf(" %d of %d sections could not be analysed, so some points may be missing.", failed, len(windows)))
	}
	s.finishAnalysis(ctx, orgID, meetingID, "completed", note, len(windows), failed, merged)
}

// describeErr turns a provider failure into a sentence for the person.
func describeErr(err error) string {
	if err == nil {
		return "the analysis did not finish"
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "402") || strings.Contains(strings.ToLower(msg), "credit"):
		return "The AI provider rejected the request because the account has no credit left."
	case strings.Contains(msg, "429"):
		return "The AI provider is rate limiting requests. Try again in a few minutes."
	case errors.Is(err, context.DeadlineExceeded):
		return "The analysis took too long and was stopped."
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return "The AI provider could not analyse the meeting: " + msg
}

func (s *Service) analyseWindow(ctx context.Context, title, date string, lines []string, w window, mt *matcher, minutes []*int) ([]Finding, error) {
	p := prompts.BuildMeetingAnalysisPrompt(title, date, w.first, w.last, numberedLines(lines, w))
	resp, err := s.provider.Generate(ctx, aiProviders.GenerateRequest{
		SystemPrompt: p.System,
		UserPrompt:   p.User,
		MaxTokens:    8000,
		Temperature:  0.1,
		JSONMode:     true,
	})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Findings []rawFinding `json:"findings"`
	}
	if err := json.Unmarshal([]byte(stripJSONFences(resp.Content)), &parsed); err != nil {
		return nil, fmt.Errorf("could not read the model's answer: %w", err)
	}
	var out []Finding
	for _, raw := range parsed.Findings {
		if f, ok := verify(raw, lines, mt, minutes); ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *Service) finishAnalysis(ctx context.Context, orgID, meetingID uuid.UUID, status, noteOrErr string, windowsTotal, windowsFailed int, findings []Finding) {
	// The run's own context may have expired; saving the result must not.
	sctx, cancel := context.WithTimeout(postgres.WithOrgID(context.WithoutCancel(ctx), orgID), 2*time.Minute)
	defer cancel()
	tx, err := s.pg.Pool.Begin(sctx)
	if err != nil {
		slog.Warn("meeting analysis: could not save", "meeting_id", meetingID, "error", err)
		return
	}
	defer tx.Rollback(sctx)

	var analysisID uuid.UUID
	if err := tx.QueryRow(sctx, `SELECT id FROM meeting_analyses WHERE meeting_id = $1 AND org_id = $2`, meetingID, orgID).Scan(&analysisID); err != nil {
		slog.Warn("meeting analysis: row missing", "meeting_id", meetingID, "error", err)
		return
	}
	if _, err := tx.Exec(sctx, `DELETE FROM meeting_findings WHERE meeting_id = $1 AND org_id = $2`, meetingID, orgID); err != nil {
		slog.Warn("meeting analysis: clear old findings", "meeting_id", meetingID, "error", err)
		return
	}
	for i, f := range findings {
		cit, _ := json.Marshal(f.Citations)
		if _, err := tx.Exec(sctx, `
			INSERT INTO meeting_findings
			  (analysis_id, meeting_id, org_id, ordinal, kind, topic, text, analysis, speaker, owner, confidence, citations)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			analysisID, meetingID, orgID, i, f.Kind, f.Topic, f.Text, f.Analysis, f.Speaker, f.Owner, f.Confidence, cit); err != nil {
			slog.Warn("meeting analysis: save finding", "meeting_id", meetingID, "error", err)
			return
		}
	}
	// One column carries "what the person should know": the reason for a failed
	// run, or a note on a completed one. GetAnalysis splits it by status.
	stored := noteOrErr
	if _, err := tx.Exec(sctx, `
		UPDATE meeting_analyses
		   SET status = $3, error = NULLIF($4, ''), windows_total = $5, windows_failed = $6, completed_at = CURRENT_TIMESTAMP
		 WHERE id = $1 AND org_id = $2`, analysisID, orgID, status, stored, windowsTotal, windowsFailed); err != nil {
		slog.Warn("meeting analysis: finish", "meeting_id", meetingID, "error", err)
		return
	}
	if err := tx.Commit(sctx); err != nil {
		slog.Warn("meeting analysis: commit", "meeting_id", meetingID, "error", err)
	}
}

// GetAnalysis returns the meeting's analysis with its findings, or ErrNoAnalysis
// when none has been started.
func (s *Service) GetAnalysis(ctx context.Context, orgID, meetingID uuid.UUID) (*Analysis, error) {
	var a Analysis
	var title, transcript string
	var created time.Time
	var heldOn *time.Time
	if err := s.pg.Pool.QueryRow(ctx, `
		SELECT title, transcript, created_at, held_on FROM meetings WHERE id = $1 AND org_id = $2`,
		meetingID, orgID).Scan(&title, &transcript, &created, &heldOn); err != nil {
		return nil, ErrMeetingNotFound
	}
	var stored *string
	var completed *time.Time
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT status, error, model, windows_total, windows_failed, started_at, completed_at
		FROM meeting_analyses WHERE meeting_id = $1 AND org_id = $2`, meetingID, orgID).
		Scan(&a.Status, &stored, &a.Model, &a.WindowsTotal, &a.WindowsFailed, &a.StartedAt, &completed)
	if err != nil {
		return nil, ErrNoAnalysis
	}
	a.MeetingID, a.MeetingTitle = meetingID.String(), title
	date := created
	if heldOn != nil {
		date = *heldOn
	}
	a.MeetingDate = date.Format("2006-01-02")
	a.CompletedAt = completed
	if stored != nil {
		if a.Status == "completed" {
			a.Note = *stored
		} else {
			a.Error = *stored
		}
	}
	if a.Status == "running" && time.Since(a.StartedAt) > analysisStaleAfter {
		a.Status, a.Error = "failed", "The analysis was interrupted. Run it again."
	}
	a.Lines = SegmentTranscript(transcript)
	a.Findings = []Finding{}
	a.Counts = map[string]int{}

	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, kind, topic, text, analysis, speaker, owner, confidence, citations
		FROM meeting_findings WHERE meeting_id = $1 AND org_id = $2 ORDER BY ordinal`, meetingID, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f Finding
		var id uuid.UUID
		var cit []byte
		if err := rows.Scan(&id, &f.Kind, &f.Topic, &f.Text, &f.Analysis, &f.Speaker, &f.Owner, &f.Confidence, &cit); err != nil {
			return nil, err
		}
		f.ID = id.String()
		_ = json.Unmarshal(cit, &f.Citations)
		a.Findings = append(a.Findings, f)
		a.Counts[f.Kind]++
	}
	return &a, rows.Err()
}

// SetHeldOn records the day the meeting took place.
func (s *Service) SetHeldOn(ctx context.Context, orgID, meetingID uuid.UUID, day time.Time) error {
	ct, err := s.pg.Pool.Exec(ctx, `UPDATE meetings SET held_on = $3 WHERE id = $1 AND org_id = $2`, meetingID, orgID, day.Format("2006-01-02"))
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrMeetingNotFound
	}
	return nil
}

// csvSafe stops a spreadsheet reading a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteAnalysisCSV writes the findings as a spreadsheet: one row per finding.
func WriteAnalysisCSV(w io.Writer, a *Analysis) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"Meeting", "Date", "Type", "Topic", "Finding", "Speaker", "Owner", "Confidence", "Minute", "Lines", "Evidence"}); err != nil {
		return err
	}
	for _, f := range a.Findings {
		minute, lines, quote := "", "", ""
		if len(f.Citations) > 0 {
			c := f.Citations[0]
			if c.Minute != nil {
				minute = itoa(*c.Minute)
			}
			lines = itoa(c.LineStart)
			if c.LineEnd != c.LineStart {
				lines += "-" + itoa(c.LineEnd)
			}
			quote = c.Quote
		}
		if err := cw.Write([]string{
			csvSafe(a.MeetingTitle), a.MeetingDate, f.Kind, csvSafe(f.Topic), csvSafe(f.Text),
			csvSafe(f.Speaker), csvSafe(f.Owner), f.Confidence, minute, lines, csvSafe(quote),
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
