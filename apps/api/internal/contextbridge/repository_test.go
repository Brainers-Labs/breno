package contextbridge

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRow2 struct{ fn func(dest ...any) error }

func (r fakeRow2) Scan(dest ...any) error { return r.fn(dest...) }

type fakeRows2 struct {
	idx  int
	rows [][]any
	err  error
}

func (f *fakeRows2) Close()                                       {}
func (f *fakeRows2) Err() error                                   { return f.err }
func (f *fakeRows2) CommandTag() pgconn.CommandTag                { return pgconn.NewCommandTag("") }
func (f *fakeRows2) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (f *fakeRows2) Next() bool                                   { f.idx++; return f.idx <= len(f.rows) }
func (f *fakeRows2) Scan(dest ...any) error {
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
		case *time.Time:
			if val, ok := v.(time.Time); ok {
				*d = val
			}
		case **time.Time:
			if v == nil {
				*d = nil
			} else if val, ok := v.(time.Time); ok {
				t2 := val
				*d = &t2
			}
		}
	}
	return nil
}
func (f *fakeRows2) Values() ([]any, error) { return nil, nil }
func (f *fakeRows2) RawValues() [][]byte    { return nil }
func (f *fakeRows2) Conn() *pgx.Conn        { return nil }

type fakePool2 struct {
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (p *fakePool2) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if p.execFn != nil {
		return p.execFn(ctx, sql, args...)
	}
	return pgconn.NewCommandTag(""), nil
}
func (p *fakePool2) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if p.queryFn != nil {
		return p.queryFn(ctx, sql, args...)
	}
	return &fakeRows2{}, nil
}
func (p *fakePool2) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if p.queryRowFn != nil {
		return p.queryRowFn(ctx, sql, args...)
	}
	return fakeRow2{fn: func(...any) error { return pgx.ErrNoRows }}
}

func TestPGRepositoryCreateAndGet(t *testing.T) {
	pool := &fakePool2{}
	r := NewRepositoryWithPool(pool)
	b := &BridgeRequest{SourceWorkspaceID: uuid.New(), TargetWorkspaceID: uuid.New(), ActorID: uuid.New(), Reason: "acme", Status: StatusPending, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := r.Create(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if b.ID == uuid.Nil {
		t.Fatal("id set")
	}
}

func TestPGRepositoryGet(t *testing.T) {
	id := uuid.New()
	src := uuid.New()
	tgt := uuid.New()
	actor := uuid.New()
	now := time.Now()
	exp := now.Add(24 * time.Hour)
	pool := &fakePool2{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow2{fn: func(dest ...any) error {
				*dest[0].(*uuid.UUID) = id
				*dest[1].(*uuid.UUID) = src
				*dest[2].(*uuid.UUID) = tgt
				*dest[3].(*uuid.UUID) = actor
				*dest[4].(*string) = "acme"
				*dest[5].(*string) = string(StatusPending)
				*dest[6].(*time.Time) = now
				*dest[7].(**time.Time) = nil
				*dest[8].(**time.Time) = &exp
				*dest[9].(*time.Time) = now
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	got, err := r.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Status != StatusPending {
		t.Fatalf("mismatch %+v", got)
	}
}

func TestPGRepositoryListByActor(t *testing.T) {
	actor := uuid.New()
	src := uuid.New()
	tgt := uuid.New()
	id := uuid.New()
	now := time.Now()
	exp := now.Add(time.Hour)
	pool := &fakePool2{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows2{rows: [][]any{{id, src, tgt, actor, "r", string(StatusPending), now, (*time.Time)(nil), exp, now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListByActor(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 got %d", len(list))
	}
}

func TestPGRepositoryUpdateStatus(t *testing.T) {
	pool := &fakePool2{}
	r := NewRepositoryWithPool(pool)
	now := time.Now()
	if err := r.UpdateStatus(context.Background(), uuid.New(), StatusConsented, &now); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateStatus(context.Background(), uuid.New(), StatusDenied, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPGAuditWriter(t *testing.T) {
	pool := &fakePool2{}
	w := NewPGAuditWriter(pool)
	if err := w.WriteAudit(context.Background(), uuid.New(), uuid.New(), "bridge.requested", "context_bridge", uuid.New().String(), "success"); err != nil {
		t.Fatal(err)
	}
}
