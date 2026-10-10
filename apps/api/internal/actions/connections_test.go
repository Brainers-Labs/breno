package actions

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	connDomain "company-brain/api/internal/connector/domain"
	"company-brain/api/internal/workspace"

	"github.com/google/uuid"
)

type fakeConnections struct {
	byOrg map[string][]*connDomain.Connector
	creds map[string]*connDomain.ConnectorCredential
}

func (f *fakeConnections) ListConnectors(_ context.Context, orgID string) ([]*connDomain.Connector, error) {
	return f.byOrg[orgID], nil
}
func (f *fakeConnections) GetCredential(_ context.Context, id string) (*connDomain.ConnectorCredential, error) {
	c, ok := f.creds[id]
	if !ok {
		return nil, errors.New("no credential")
	}
	return c, nil
}
func (f *fakeConnections) GetConfiguration(context.Context, string) (*connDomain.ConnectorConfiguration, error) {
	return nil, errors.New("none")
}

// recordingSlack remembers which credential authenticated it.
type recordingSlack struct {
	token *string
	sent  *[]string
}

func (r *recordingSlack) SupportsAction(a string) bool { return a == "slack_post" }
func (r *recordingSlack) Initialize(context.Context, *connDomain.ConnectorConfiguration) error {
	return nil
}
func (r *recordingSlack) Authenticate(_ context.Context, c *connDomain.ConnectorCredential) error {
	*r.token = string(c.EncryptedPayload)
	return nil
}
func (r *recordingSlack) ExecuteAction(context.Context, uuid.UUID, uuid.UUID, string, json.RawMessage) (json.RawMessage, error) {
	*r.sent = append(*r.sent, *r.token)
	return json.RawMessage(`{"ok":true}`), nil
}

func TestActionsRunWithTheWorkspacesOwnConnection(t *testing.T) {
	wsA, wsB, wsC := mustUUID(), mustUUID(), mustUUID()
	actor := mustUUID()
	members := map[string]bool{}
	for _, ws := range []uuid.UUID{wsA, wsB, wsC} {
		members[actor.String()+":"+ws.String()] = true
	}
	svc, repo, _ := setupService(members, nil, false, nil, nil)
	svc.SetConnections(&fakeConnections{
		byOrg: map[string][]*connDomain.Connector{
			wsA.String(): {{ID: "ca", ProviderName: "slack", Enabled: true, State: connDomain.StateHealthy}},
			wsB.String(): {{ID: "cb", ProviderName: "slack", Enabled: true, State: connDomain.StateConnected}},
			// C connected Slack once but disconnected it.
			wsC.String(): {{ID: "cc", ProviderName: "slack", Enabled: true, State: connDomain.StateDisconnected}},
		},
		creds: map[string]*connDomain.ConnectorCredential{
			"ca": {EncryptedPayload: []byte("token-A")}, "cb": {EncryptedPayload: []byte("token-B")}, "cc": {EncryptedPayload: []byte("token-C")},
		},
	})
	var sent []string
	svc.RegisterConnector("slack", "slack", "Slack", func() ConnectedExecutor {
		var tok string
		return &recordingSlack{token: &tok, sent: &sent}
	})

	run := func(ws uuid.UUID) (*Action, error) {
		a, err := svc.RequestAction(context.Background(), workspace.Workspace{ID: ws}, actor, nil, "slack", "slack_post", json.RawMessage(`{"text":"hi"}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ConfirmAction(context.Background(), a.ID, actor); err != nil {
			t.Fatal(err)
		}
		_, _, err = svc.ExecuteAction(context.Background(), a.ID, actor, nil)
		return a, err
	}
	if _, err := run(wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := run(wsB); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[0] != "token-A" || sent[1] != "token-B" {
		t.Fatalf("each workspace must use its own credential, got %v", sent)
	}

	a, err := run(wsC)
	if !errors.Is(err, ErrConnectorNotConnected) || !isNotConnected(err) {
		t.Fatalf("disconnected workspace err = %v", err)
	}
	got, _ := repo.Get(context.Background(), a.ID)
	if got.Status != StatusApproved || len(sent) != 2 {
		t.Fatal("a refused execution must not be recorded as executed and nothing may be sent")
	}
}
