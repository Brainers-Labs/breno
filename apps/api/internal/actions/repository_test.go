package actions

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakes reused from labels but local for coverage
type fakeRow struct {
	scan func(dest ...any) error
}

func (r fakeRow) Scan(dest ...any) error { return r.scan(dest...) }

type fakeRows struct {
	idx  int
	rows [][]any
	err  error
}

func (f *fakeRows) Close()                                       {}
func (f *fakeRows) Err() error                                   { return f.err }
func (f *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (f *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (f *fakeRows) Next() bool {
	f.idx++
	return f.idx <= len(f.rows)
}
func (f *fakeRows) Scan(dest ...any) error {
	if f.idx <= 0 || f.idx > len(f.rows) {
		return pgx.ErrNoRows
	}
	row := f.rows[f.idx-1]
	for i, v := range row {
		if i >= len(dest) {
			break
		}
		switch d := dest[i].(type) {
		case *uuid.UUID:
			if val, ok := v.(uuid.UUID); ok {
				*d = val
			}
		case *string:
			if val, ok := v.(string); ok {
				*d = val
			}
		case *int:
			if val, ok := v.(int); ok {
				*d = val
			}
		case *time.Time:
			if val, ok := v.(time.Time); ok {
				*d = val
			}
		case **time.Time:
			if v == nil {
				*d = nil
			} else if val, ok := v.(time.Time); ok {
				*d = &val
			}
		case *[]byte:
			if val, ok := v.([]byte); ok {
				*d = val
			}
		case *json.RawMessage:
			if val, ok := v.([]byte); ok {
				*d = json.RawMessage(val)
			}
		default:
			_ = d
		}
	}
	return nil
}
func (f *fakeRows) Values() ([]any, error) { return nil, nil }
func (f *fakeRows) RawValues() [][]byte    { return nil }
func (f *fakeRows) Conn() *pgx.Conn        { return nil }

type fakePool struct {
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (p *fakePool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if p.execFn != nil {
		return p.execFn(ctx, sql, args...)
	}
	return pgconn.NewCommandTag(""), nil
}
func (p *fakePool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if p.queryFn != nil {
		return p.queryFn(ctx, sql, args...)
	}
	return &fakeRows{}, nil
}
func (p *fakePool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if p.queryRowFn != nil {
		return p.queryRowFn(ctx, sql, args...)
	}
	return fakeRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func TestPGRepositoryCreate(t *testing.T) {
	pool := &fakePool{
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	r := NewRepositoryWithPool(pool)
	a := &Action{WorkspaceID: uuid.New(), ActorID: uuid.New(), ConnectorKey: "slack", ActionName: "slack_post", Payload: json.RawMessage(`{"text":"hi"}`), Status: StatusPending, LadderLevel: 2, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := r.Create(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if a.ID == uuid.Nil {
		t.Fatal("id set")
	}
}

func TestPGRepositoryGet(t *testing.T) {
	id := uuid.New()
	ws := uuid.New()
	actor := uuid.New()
	now := time.Now()
	payload := []byte(`{"text":"hi"}`)
	result := []byte(`{"ok":true}`)
	pool := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(dest ...any) error {
				*dest[0].(*uuid.UUID) = id
				*dest[1].(*uuid.UUID) = ws
				*dest[2].(*uuid.UUID) = actor
				*dest[3].(*string) = "slack"
				*dest[4].(*string) = "slack_post"
				*dest[5].(*[]byte) = payload
				*dest[6].(*string) = string(StatusPending)
				*dest[7].(*int) = 2
				*dest[8].(*[]byte) = result
				*dest[9].(*time.Time) = now
				*dest[10].(**time.Time) = nil
				*dest[11].(**time.Time) = nil
				*dest[12].(*time.Time) = now
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	a, err := r.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != id || a.Status != StatusPending || a.LadderLevel != 2 {
		t.Fatalf("got %+v", a)
	}
}

func TestPGRepositoryUpdateStatus(t *testing.T) {
	pool := &fakePool{}
	r := NewRepositoryWithPool(pool)
	id := uuid.New()
	if err := r.UpdateStatus(context.Background(), id, StatusApproved, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateStatus(context.Background(), id, StatusExecuted, json.RawMessage(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateStatus(context.Background(), id, StatusDenied, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPGRepositoryListByWorkspace(t *testing.T) {
	ws := uuid.New()
	id := uuid.New()
	actor := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{id, ws, actor, "slack", "slack_post", []byte(`{"text":"hi"}`), string(StatusPending), 2, []byte(`{}`), now, (*time.Time)(nil), (*time.Time)(nil), now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListByWorkspace(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d", len(list))
	}
}

func TestPGRepositoryListByActor(t *testing.T) {
	actor := uuid.New()
	ws := uuid.New()
	id := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{id, ws, actor, "slack", "slack_post", []byte(`{"text":"hi"}`), string(StatusPending), 2, []byte(`{}`), now, (*time.Time)(nil), (*time.Time)(nil), now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListByActor(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d", len(list))
	}
}

func TestPGAuditWriter(t *testing.T) {
	pool := &fakePool{
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("INSERT 1"), nil
		},
	}
	w := NewPGAuditWriter(pool)
	if err := w.WriteAudit(context.Background(), uuid.New(), uuid.New(), "action.executed", uuid.New().String(), "success", map[string]any{"risk": "medium"}); err != nil {
		t.Fatal(err)
	}
}
