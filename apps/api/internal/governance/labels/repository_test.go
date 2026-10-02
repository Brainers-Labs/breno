package labels

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeRow implements pgx.Row
type fakeRow struct {
	scan func(dest ...any) error
}

func (r fakeRow) Scan(dest ...any) error { return r.scan(dest...) }

// fakeRows implements pgx.Rows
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
		case **uuid.UUID:
			if v == nil {
				*d = nil
			} else if val, ok := v.(uuid.UUID); ok {
				*d = &val
			}
		case *string:
			if val, ok := v.(string); ok {
				*d = val
			}
		case *time.Time:
			if val, ok := v.(time.Time); ok {
				*d = val
			}
		default:
			// fallback via type assertion for *string etc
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

func TestPGRepositoryCreateLabel(t *testing.T) {
	pool := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(dest ...any) error {
				*dest[0].(*time.Time) = time.Now()
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	lbl := &Label{WorkspaceID: uuid.New(), Name: "HR", Sensitivity: SensitivityConfidential}
	if err := r.CreateLabel(context.Background(), lbl); err != nil {
		t.Fatal(err)
	}
	if lbl.ID == uuid.Nil {
		t.Fatal("id should be set")
	}
}

func TestPGRepositoryGetLabel(t *testing.T) {
	id := uuid.New()
	ws := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(dest ...any) error {
				*dest[0].(*uuid.UUID) = id
				*dest[1].(*uuid.UUID) = ws
				*dest[2].(*string) = "HR"
				*dest[3].(*string) = SensitivityConfidential
				*dest[4].(*string) = ""
				*dest[5].(**uuid.UUID) = nil
				*dest[6].(*time.Time) = now
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	lbl, err := r.GetLabel(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if lbl.Sensitivity != SensitivityConfidential {
		t.Fatalf("got %s", lbl.Sensitivity)
	}
}

func TestPGRepositoryListLabels(t *testing.T) {
	ws := uuid.New()
	id := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{id, ws, "HR", SensitivityConfidential, "", (*uuid.UUID)(nil), now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListLabels(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d", len(list))
	}
}

func TestPGRepositoryGrantAndRevoke(t *testing.T) {
	pool := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(dest ...any) error {
				*dest[0].(*time.Time) = time.Now()
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	ws := uuid.New()
	lbl := uuid.New()
	role := uuid.New()
	g := &Grant{WorkspaceID: ws, LabelID: lbl, RoleID: &role}
	if err := r.GrantLabel(context.Background(), g); err != nil {
		t.Fatal(err)
	}
	if g.ID == uuid.Nil {
		t.Fatal("grant id set")
	}
	if err := r.RevokeGrant(context.Background(), ws, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteLabel(context.Background(), ws, lbl); err != nil {
		t.Fatal(err)
	}
}

func TestPGRepositoryListGrants(t *testing.T) {
	ws := uuid.New()
	id := uuid.New()
	lbl := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{id, ws, lbl, (*uuid.UUID)(nil), (*uuid.UUID)(nil), (*uuid.UUID)(nil), now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListGrants(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d", len(list))
	}
}

func TestPGRepositoryAllowedSensitivities(t *testing.T) {
	ws := uuid.New()
	user := uuid.New()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{SensitivityConfidential}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	out, err := r.AllowedSensitivities(context.Background(), ws, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out[SensitivityConfidential]; !ok {
		t.Fatal("should contain confidential")
	}
	if _, ok := out[SensitivityPublic]; !ok {
		t.Fatal("should always contain public")
	}
}

func TestPGRepositoryListGrantsForActor(t *testing.T) {
	ws := uuid.New()
	user := uuid.New()
	id := uuid.New()
	lbl := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return &fakeRows{rows: [][]any{{id, ws, lbl, (*uuid.UUID)(nil), &user, (*uuid.UUID)(nil), now}}}, nil
		},
	}
	r := NewRepositoryWithPool(pool)
	list, err := r.ListGrantsForActor(context.Background(), ws, user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("got %d", len(list))
	}
}

func TestPGRepositoryGetBySensitivity(t *testing.T) {
	ws := uuid.New()
	id := uuid.New()
	now := time.Now()
	pool := &fakePool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return fakeRow{scan: func(dest ...any) error {
				*dest[0].(*uuid.UUID) = id
				*dest[1].(*uuid.UUID) = ws
				*dest[2].(*string) = "HR"
				*dest[3].(*string) = SensitivityConfidential
				*dest[4].(*string) = ""
				*dest[5].(**uuid.UUID) = nil
				*dest[6].(*time.Time) = now
				return nil
			}}
		},
	}
	r := NewRepositoryWithPool(pool)
	lbl, err := r.GetLabelBySensitivity(context.Background(), ws, SensitivityConfidential)
	if err != nil {
		t.Fatal(err)
	}
	if lbl.ID != id {
		t.Fatal("id mismatch")
	}
}
