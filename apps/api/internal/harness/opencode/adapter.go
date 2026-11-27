package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"company-brain/api/internal/harness"

	"github.com/google/uuid"
)

// Adapter drives OpenCode as a coding employee. The first version uses the
// synchronous message response (text + tool parts); SSE streaming is the next
// increment and already has a client method.
type Adapter struct {
	Client        *Client
	Store         harness.Store
	Agent         string
	Provider      string
	Model         string
	PromptTimeout time.Duration
	Log           *slog.Logger

	mu sync.Mutex
}

// NewAdapter wires the adapter. Defaults are the coding-employee profile.
func NewAdapter(client *Client, store harness.Store, log *slog.Logger) *Adapter {
	if log == nil {
		log = slog.Default()
	}
	return &Adapter{
		Client: client, Store: store, Agent: "coding-employee",
		PromptTimeout: 30 * time.Minute, Log: log,
	}
}

// Start creates the Breno session, creates the OpenCode session and submits
// the prompt in the background.
func (a *Adapter) Start(ctx context.Context, req harness.StartRequest) (*harness.Session, error) {
	if a == nil || a.Client == nil || a.Store == nil {
		return nil, errors.New("opencode: adapter is not configured")
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	s := &harness.Session{
		ID: uuid.New(), OrgID: req.OrgID, EmployeeID: req.EmployeeID,
		EmployeeVersion: req.EmployeeVersion, CreatedBy: req.CreatedBy,
		Harness: "opencode", HarnessVersion: "2.3.0", Status: harness.StatusQueued,
		Task: req.Task, Context: req.Context, ModelProvider: req.ModelProvider,
		Model: req.Model, BudgetCoins: req.BudgetCoins, CreatedAt: now,
	}
	if s.Context == nil {
		s.Context = json.RawMessage(`{}`)
	}
	if err := a.Store.CreateSession(ctx, s); err != nil {
		return nil, err
	}
	provider, model := a.Provider, a.Model
	if req.ModelProvider != "" {
		provider = req.ModelProvider
	}
	if req.Model != "" {
		model = req.Model
	}
	runtimeID, err := a.Client.CreateSession(ctx, req.Task, a.Agent, provider, model)
	if err != nil {
		a.fail(ctx, s, "opencode: create session: "+err.Error())
		return nil, err
	}
	s.RuntimeSessionID = runtimeID
	if err := s.Transition(harness.StatusRunning); err != nil {
		return nil, err
	}
	if err := a.Store.UpdateSession(ctx, s); err != nil {
		return nil, err
	}
	if _, err := a.Store.AppendEvent(ctx, s.OrgID, s.ID, harness.EventSessionStarted, mustJSON(map[string]any{
		"harness": "opencode", "runtime_session_id": runtimeID,
	})); err != nil {
		return nil, err
	}
	go a.runPrompt(s) // #nosec G118 -- detached background work intentionally outlives the request
	return s, nil
}

func (a *Adapter) runPrompt(s *harness.Session) {
	ctx, cancel := context.WithTimeout(context.Background(), a.PromptTimeout)
	defer cancel()
	if err := a.Client.Prompt(ctx, s.RuntimeSessionID, s.Task); err != nil {
		a.fail(ctx, s, "opencode: prompt: "+err.Error())
		return
	}
	if err := a.Client.Wait(ctx, s.RuntimeSessionID); err != nil {
		a.fail(ctx, s, "opencode: wait: "+err.Error())
		return
	}
	info, err := a.Client.Session(ctx, s.RuntimeSessionID)
	if err != nil {
		a.fail(ctx, s, "opencode: session: "+err.Error())
		return
	}
	if info.Outcome == "failed" {
		a.fail(ctx, s, "opencode: the runtime reported the session failed (check the model key and logs)")
		return
	}
	messages, err := a.Client.Messages(ctx, s.RuntimeSessionID)
	if err != nil {
		a.fail(ctx, s, "opencode: messages: "+err.Error())
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.Status.Terminal() {
		return
	}
	for _, msg := range messages {
		if msg.Type != "assistant" {
			continue
		}
		for _, part := range msg.Content {
			switch part.Type {
			case "text":
				if part.Text == "" {
					continue
				}
				_, _ = a.Store.AppendEvent(ctx, s.OrgID, s.ID, harness.EventMessage, mustJSON(map[string]any{
					"role": "assistant", "text": part.Text,
				}))
			case "tool":
				var state ToolState
				_ = json.Unmarshal(part.State, &state)
				typ := harness.EventToolCompleted
				if state.Status == "running" || state.Status == "streaming" {
					typ = harness.EventToolStarted
				}
				_, _ = a.Store.AppendEvent(ctx, s.OrgID, s.ID, typ, mustJSON(map[string]any{
					"tool": part.Name, "status": state.Status, "title": state.Title,
					"output": state.Output, "error": state.Error,
				}))
			}
		}
	}
	_ = s.Transition(harness.StatusCompleted)
	_, _ = a.Store.AppendEvent(ctx, s.OrgID, s.ID, harness.EventCompleted, mustJSON(map[string]any{
		"runtime_session_id": s.RuntimeSessionID,
	}))
	_ = a.Store.UpdateSession(ctx, s)
}

func (a *Adapter) Stream(ctx context.Context, orgID, sessionID uuid.UUID, sink harness.Sink) error {
	events, err := a.Store.Events(ctx, orgID, sessionID, 0)
	if err != nil {
		return err
	}
	for _, ev := range events {
		if err := sink(ev); err != nil {
			return err
		}
	}
	return nil
}

// Decide is intentionally not implemented on the runtime adapter: employee
// approvals are resolved by the Breno control plane, which resumes the
// session through its own job. Returning an error keeps the boundary honest.
func (a *Adapter) Decide(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool, string) error {
	return errors.New("opencode: approvals are resolved by the control plane")
}

func (a *Adapter) Cancel(ctx context.Context, orgID, sessionID uuid.UUID) error {
	s, err := a.Store.GetSession(ctx, orgID, sessionID)
	if err != nil {
		return err
	}
	if s.Status.Terminal() {
		return harness.ErrTerminal
	}
	if s.RuntimeSessionID != "" {
		_ = a.Client.Abort(ctx, s.RuntimeSessionID)
	}
	if _, err := a.Store.AppendEvent(ctx, orgID, sessionID, harness.EventCancelled, mustJSON(map[string]any{
		"reason": "cancelled by user",
	})); err != nil {
		return err
	}
	if err := s.Transition(harness.StatusCancelled); err != nil {
		return err
	}
	return a.Store.UpdateSession(ctx, s)
}

func (a *Adapter) fail(ctx context.Context, s *harness.Session, message string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.Status.Terminal() {
		return
	}
	s.Error = message
	_ = s.Transition(harness.StatusFailed)
	_, _ = a.Store.AppendEvent(ctx, s.OrgID, s.ID, harness.EventFailed, mustJSON(map[string]any{"error": message}))
	_ = a.Store.UpdateSession(ctx, s)
	a.Log.Warn("opencode session failed", "session_id", s.ID, "error", message)
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

var _ harness.Adapter = (*Adapter)(nil)
