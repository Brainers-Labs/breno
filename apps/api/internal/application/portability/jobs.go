package portability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"company-brain/api/internal/application/services"
	"company-brain/api/internal/governance/access"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Export job lifecycle. The queue mirrors migration 089's processing_jobs so
// the codebase has one leasing idiom, not two.
const (
	ExportQueued    = "queued"
	ExportRunning   = "running"
	ExportCompleted = "completed"
	ExportFailed    = "failed"
	ExportExpired   = "expired"
	ExportCancelled = "cancelled"

	// ExportLease is how long a worker holds a job before another may reclaim
	// it. Longer than the AI worker's two minutes: an export reads every item
	// and streams it, so a big workspace legitimately takes a while.
	ExportLease = 5 * time.Minute
	// ExportRetention is how long a finished archive stays downloadable.
	ExportRetention = 7 * 24 * time.Hour
	// ExportMaxAttempts bounds retries of a failed export.
	ExportMaxAttempts = 3

	// Rate limits. An export is the user's right and is never billed, so the
	// only thing to protect against is a loop of them.
	maxRunningPerUser = 3
	maxPerDayPerUser  = 10
)

// MaxSyncItems caps every export path that must produce its whole answer
// inside one request: the synchronous REST routes, and the MCP tool result.
// Past it, the caller is given an export job to poll instead — the job streams
// to object storage, so nothing about it depends on the size of the workspace.
const MaxSyncItems = 500

var (
	// ErrTooManyExports: the caller already has the maximum running, or has
	// asked for more than the daily allowance.
	ErrTooManyExports = errors.New("you already have exports running — wait for one to finish")
	// ErrExportNotReady: the archive is not downloadable yet.
	ErrExportNotReady = errors.New("this export is not ready to download")
	// ErrNotWorkspaceManager: a workspace-scope export is admins/owners only.
	ErrNotWorkspaceManager = errors.New("only workspace admins can export the whole workspace")
	// ErrExportGone: the job does not exist, is not the caller's, or was
	// swept. All three are the same answer — a caller must not be able to
	// probe for another user's job ids.
	ErrExportGone = errors.New("export not found")
)

// ExportOptions selects what a job produces.
type ExportOptions struct {
	// Scope is ScopePersonal or ScopeWorkspace.
	Scope string
	// IncludeAccount adds the requester's own account data to the archive —
	// the "download my data" request.
	IncludeAccount bool
}

// ExportJob is one row of export_jobs.
type ExportJob struct {
	ID             string          `json:"id"`
	OrgID          string          `json:"org_id"`
	RequestedBy    string          `json:"requested_by"`
	Scope          string          `json:"scope"`
	IncludeAccount bool            `json:"include_account"`
	Status         string          `json:"status"`
	Progress       json.RawMessage `json:"progress"`
	ItemCount      int             `json:"item_count"`
	Bytes          int64           `json:"bytes"`
	SHA256         string          `json:"sha256,omitempty"`
	Error          string          `json:"error,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	ExpiresAt      *time.Time      `json:"expires_at,omitempty"`
	Attempts       int             `json:"attempts"`

	storagePath *string
}

const exportJobCols = `id::text, org_id::text, requested_by::text, scope, include_account, status, progress,
	item_count, bytes, COALESCE(sha256,''), COALESCE(error,''),
	created_at, started_at, finished_at, expires_at, attempts, storage_path`

func scanExportJob(row interface{ Scan(...any) error }) (*ExportJob, error) {
	j := &ExportJob{}
	err := row.Scan(&j.ID, &j.OrgID, &j.RequestedBy, &j.Scope, &j.IncludeAccount, &j.Status, &j.Progress,
		&j.ItemCount, &j.Bytes, &j.SHA256, &j.Error,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.ExpiresAt, &j.Attempts, &j.storagePath)
	if err != nil {
		return nil, err
	}
	return j, nil
}

// isNoRows reports whether a claim query found nothing, which is the normal
// "queue is empty" outcome rather than a failure.
func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// EnqueueExport creates a job, after checking the caller may ask for it and
// is not already at a limit. Nothing is exported here; a worker does that.
func (s *Service) EnqueueExport(ctx context.Context, caller access.Caller, opts ExportOptions) (*ExportJob, error) {
	scope := opts.Scope
	if scope != ScopePersonal && scope != ScopeWorkspace {
		return nil, fmt.Errorf("portability: unknown scope %q", scope)
	}
	if caller.OrgID == "" || caller.UserID == "" {
		return nil, ErrExportGone
	}
	// Account data is the caller's own, so it can only ride on a personal
	// export — there is no such thing as exporting someone else's sessions.
	if opts.IncludeAccount && scope != ScopePersonal {
		return nil, fmt.Errorf("portability: account data is only in a personal export")
	}
	if scope == ScopeWorkspace {
		ok, err := s.isWorkspaceManager(ctx, caller)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotWorkspaceManager
		}
	}
	if err := s.checkExportLimits(ctx, caller); err != nil {
		return nil, err
	}
	job, err := scanExportJob(s.pg.Pool.QueryRow(ctx, `
		INSERT INTO export_jobs (org_id, requested_by, scope, include_account)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		RETURNING `+exportJobCols, caller.OrgID, caller.UserID, scope, opts.IncludeAccount))
	if err != nil {
		return nil, fmt.Errorf("create export job: %w", err)
	}
	return job, nil
}

// checkExportLimits enforces the rolling daily allowance and the concurrent
// ceiling.
func (s *Service) checkExportLimits(ctx context.Context, caller access.Caller) error {
	var running, today int
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE status IN ('queued','running')),
		  COUNT(*) FILTER (WHERE created_at > CURRENT_TIMESTAMP - INTERVAL '24 hours')
		FROM export_jobs WHERE requested_by = $1::uuid`, caller.UserID).Scan(&running, &today)
	if err != nil {
		return fmt.Errorf("check export limits: %w", err)
	}
	if running >= maxRunningPerUser || today >= maxPerDayPerUser {
		return ErrTooManyExports
	}
	return nil
}

// ListExports returns the caller's own jobs, newest first. allWorkspace
// additionally returns other members' workspace-scope jobs, for a manager.
func (s *Service) ListExports(ctx context.Context, caller access.Caller, allWorkspace bool) ([]*ExportJob, error) {
	if allWorkspace {
		ok, err := s.isWorkspaceManager(ctx, caller)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotWorkspaceManager
		}
	}
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT `+exportJobCols+` FROM export_jobs
		WHERE org_id = $1::uuid
		  AND (requested_by = $2::uuid OR ($3 AND scope = 'workspace'))
		ORDER BY created_at DESC LIMIT 100`, caller.OrgID, caller.UserID, allWorkspace)
	if err != nil {
		return nil, fmt.Errorf("list export jobs: %w", err)
	}
	defer rows.Close()
	var out []*ExportJob
	for rows.Next() {
		j, err := scanExportJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// GetExport returns one job the caller is allowed to see.
func (s *Service) GetExport(ctx context.Context, caller access.Caller, id string) (*ExportJob, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrExportGone
	}
	// Workspace jobs are visible to any manager of the workspace; personal
	// jobs only to the person who asked for them.
	j, err := scanExportJob(s.pg.Pool.QueryRow(ctx, `
		SELECT `+exportJobCols+` FROM export_jobs
		WHERE id = $1::uuid AND org_id = $2::uuid
		  AND (requested_by = $3::uuid OR scope = 'workspace')`,
		id, caller.OrgID, caller.UserID))
	if err != nil {
		return nil, ErrExportGone
	}
	if j.Scope == ScopeWorkspace && j.RequestedBy != caller.UserID {
		ok, err := s.isWorkspaceManager(ctx, caller)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrExportGone
		}
	}
	return j, nil
}

// CancelExport stops a job that has not finished, or deletes a finished one's
// archive. Either way the row stays, so the caller can see what happened.
func (s *Service) CancelExport(ctx context.Context, caller access.Caller, id string) error {
	j, err := s.GetExport(ctx, caller, id)
	if err != nil {
		return err
	}
	if j.RequestedBy != caller.UserID {
		return ErrExportGone
	}
	switch j.Status {
	case ExportQueued, ExportRunning:
		_, err = s.pg.Pool.Exec(ctx, `
			UPDATE export_jobs SET status = 'cancelled', finished_at = CURRENT_TIMESTAMP,
			       lease_expires_at = NULL, progress = '{}'::jsonb
			WHERE id = $1::uuid AND status IN ('queued','running')`, j.ID)
		return err
	default:
		if j.storagePath != nil && s.storage != nil {
			// A missing object is the outcome we wanted anyway.
			_ = s.storage.Delete(ctx, *j.storagePath)
		}
		_, err = s.pg.Pool.Exec(ctx, `
			UPDATE export_jobs SET status = 'expired', storage_path = NULL, sha256 = NULL
			WHERE id = $1::uuid`, j.ID)
		return err
	}
}

// OpenExportArchive returns the archive of a completed job. The caller must
// be able to see the job, and the job must still be within its window.
func (s *Service) OpenExportArchive(ctx context.Context, caller access.Caller, id string) (io.ReadCloser, *ExportJob, error) {
	j, err := s.GetExport(ctx, caller, id)
	if err != nil {
		return nil, nil, err
	}
	if j.Status != ExportCompleted || j.storagePath == nil || s.storage == nil {
		return nil, nil, ErrExportNotReady
	}
	rc, err := s.storage.Get(ctx, *j.storagePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open archive: %w", err)
	}
	return rc, j, nil
}

// isWorkspaceManager reports whether the caller is an owner or admin of the
// workspace. The membership row is the authority; the caller's RBAC roles are
// not consulted, so a label grant can never promote someone to manager.
func (s *Service) isWorkspaceManager(ctx context.Context, caller access.Caller) (bool, error) {
	if caller.UserID == "" || caller.OrgID == "" {
		return false, nil
	}
	var role string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT role FROM organization_members
		WHERE org_id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL`,
		caller.OrgID, caller.UserID).Scan(&role)
	if err != nil {
		return false, nil // no membership: not a manager, and not an error
	}
	switch role {
	case "owner", "admin", "super_admin":
		return true, nil
	default:
		return false, nil
	}
}

// --- worker --------------------------------------------------------------

// RunExportWorkers runs a small pool of export workers until ctx ends. No
// leader election: jobs are claimed with SKIP LOCKED under a lease, so every
// replica may run a pool safely (the same reason the AI worker needs no
// leader).
func (s *Service) RunExportWorkers(ctx context.Context, workers int, log *slog.Logger) {
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		go s.exportWorkerLoop(ctx, log)
	}
}

func (s *Service) exportWorkerLoop(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for {
				claimed, err := s.runOneExport(ctx, log)
				if err != nil {
					log.Error("export worker", "error", err)
					break
				}
				if !claimed {
					break // queue drained; wait for the next tick
				}
			}
		}
	}
}

// claimExport takes the oldest due job, or reports false when none is due.
func (s *Service) claimExport(ctx context.Context) (*ExportJob, error) {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	job, err := scanExportJob(tx.QueryRow(ctx, `
		SELECT `+exportJobCols+` FROM export_jobs
		WHERE status = 'queued' AND next_attempt_at <= CURRENT_TIMESTAMP
		ORDER BY created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED`))
	if err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE export_jobs
		SET status = 'running', attempts = attempts + 1,
		    started_at = COALESCE(started_at, CURRENT_TIMESTAMP),
		    lease_expires_at = CURRENT_TIMESTAMP + $2::interval, error = NULL
		WHERE id = $1::uuid`, job.ID, ExportLease.String()); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	job.Status = ExportRunning
	job.Attempts++
	return job, nil
}

// runOneExport claims and processes one job. It reports whether a job was
// claimed at all, so the loop knows when the queue is drained.
func (s *Service) runOneExport(ctx context.Context, log *slog.Logger) (bool, error) {
	job, err := s.claimExport(ctx)
	if err != nil || job == nil {
		return false, err
	}
	if err := s.executeExport(ctx, job, log); err != nil {
		log.Error("export failed", "job", job.ID, "error", err)
		if ferr := s.failExport(ctx, job, err); ferr != nil {
			return true, ferr
		}
		return true, nil
	}
	return true, nil
}

// executeExport collects, streams to storage and completes the job.
func (s *Service) executeExport(ctx context.Context, job *ExportJob, log *slog.Logger) error {
	if s.storage == nil {
		return services.Permanent(errors.New("object storage is not configured"))
	}
	orgUUID, err := uuid.Parse(job.OrgID)
	if err != nil {
		return services.Permanent(fmt.Errorf("bad org id on job %s: %w", job.ID, err))
	}
	// The worker acts as the requester: the read rule is evaluated with their
	// identity, so the archive contains exactly what they may read. This is
	// the whole reason a workspace export is not a table dump.
	ctx = postgres.WithOrgID(ctx, orgUUID)
	roles, err := s.access.ResolveRoles(ctx, orgUUID, uuid.MustParse(job.RequestedBy))
	if err != nil {
		return fmt.Errorf("resolve roles: %w", err)
	}
	caller := access.Caller{
		OrgID:   job.OrgID,
		UserID:  job.RequestedBy,
		RoleIDs: access.RoleStrings(roles),
	}

	snap, err := s.Collect(ctx, caller, CollectOptions{Scope: job.Scope, IncludeAccount: job.IncludeAccount})
	if err != nil {
		// Nothing to export is a legitimate, non-retryable outcome.
		if errors.Is(err, ErrNothingToExport) {
			return services.Permanent(err)
		}
		return err
	}
	if err := s.setExportProgress(ctx, job.ID, map[string]any{
		"phase": "writing", "items_total": len(snap.Bundle.Items),
	}); err != nil {
		log.Warn("could not record export progress", "job", job.ID, "error", err)
	}

	// The archive is produced and consumed at once: WriteArchive writes into
	// a pipe, and storage reads from the other end through a hasher. Nothing
	// ever holds the archive in memory, and the digest is taken from exactly
	// the bytes that land in the object store.
	storagePath := fmt.Sprintf("exports/%s/%s.zip", job.OrgID, job.ID)
	pr, pw := io.Pipe()
	writeErr := make(chan error, 1)
	go func() {
		err := WriteArchive(ctx, pw, snap)
		// CloseWithError propagates a write failure to the reader; on success
		// it is Close, which ends the reader's io.Copy cleanly.
		pw.CloseWithError(err)
		writeErr <- err
	}()

	digest := sha256.New()
	size, saveErr := s.storage.Save(ctx, storagePath, io.TeeReader(pr, digest))
	if err := <-writeErr; err != nil {
		return fmt.Errorf("write archive: %w", err)
	}
	if saveErr != nil {
		return fmt.Errorf("store archive: %w", saveErr)
	}
	sum := hex.EncodeToString(digest.Sum(nil))

	if err := s.completeExport(ctx, job.ID, storagePath, sum, size, len(snap.Bundle.Items)); err != nil {
		// The archive exists but the row does not know it; leave the object
		// for the sweeper rather than orphaning it silently.
		return err
	}
	log.Info("export completed", "job", job.ID, "items", len(snap.Bundle.Items), "bytes", size)
	return nil
}

func (s *Service) setExportProgress(ctx context.Context, id string, progress map[string]any) error {
	b, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	_, err = s.pg.Pool.Exec(ctx, `
		UPDATE export_jobs SET progress = $2::jsonb, lease_expires_at = CURRENT_TIMESTAMP + $3::interval
		WHERE id = $1::uuid`, id, string(b), ExportLease.String())
	return err
}

func (s *Service) completeExport(ctx context.Context, id, path, sum string, size int64, items int) error {
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE export_jobs
		SET status = 'completed', storage_path = $2, sha256 = $3, bytes = $4, item_count = $5,
		    finished_at = CURRENT_TIMESTAMP, expires_at = CURRENT_TIMESTAMP + $6::interval,
		    lease_expires_at = NULL, progress = '{}'::jsonb, error = NULL
		WHERE id = $1::uuid`, id, path, sum, size, items, ExportRetention.String())
	return err
}

// failExport records the failure, re-queueing with backoff while attempts
// remain.
func (s *Service) failExport(ctx context.Context, job *ExportJob, cause error) error {
	if services.IsPermanent(cause) || job.Attempts >= ExportMaxAttempts {
		_, err := s.pg.Pool.Exec(ctx, `
			UPDATE export_jobs SET status = 'failed', error = $2, finished_at = CURRENT_TIMESTAMP,
			       lease_expires_at = NULL
			WHERE id = $1::uuid`, job.ID, cause.Error())
		return err
	}
	backoff := services.Backoff(job.Attempts, 30*time.Second, 30*time.Minute)
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE export_jobs
		SET status = 'queued', error = $2, lease_expires_at = NULL,
		    next_attempt_at = CURRENT_TIMESTAMP + $3::interval
		WHERE id = $1::uuid`, job.ID, cause.Error(), backoff.String())
	return err
}

// ReapExports returns jobs whose worker died mid-export to the queue (or
// fails them once attempts are exhausted).
func (s *Service) ReapExports(ctx context.Context) (int, error) {
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE export_jobs
		SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END,
		    finished_at = CASE WHEN attempts >= max_attempts THEN CURRENT_TIMESTAMP ELSE NULL END,
		    error = COALESCE(error, 'export worker stopped before finishing'),
		    lease_expires_at = NULL
		WHERE status = 'running' AND lease_expires_at IS NOT NULL
		  AND lease_expires_at < CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// SweepExportArchives deletes archives past their download window and marks
// the jobs expired. The row survives: the export did happen, and the caller
// can ask for another.
func (s *Service) SweepExportArchives(ctx context.Context) (int, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id::text, storage_path FROM export_jobs
		WHERE status = 'completed' AND storage_path IS NOT NULL
		  AND expires_at IS NOT NULL AND expires_at < CURRENT_TIMESTAMP
		LIMIT 200`)
	if err != nil {
		return 0, err
	}
	type victim struct{ id, path string }
	var victims []victim
	for rows.Next() {
		var v victim
		if err := rows.Scan(&v.id, &v.path); err != nil {
			rows.Close()
			return 0, err
		}
		victims = append(victims, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	swept := 0
	for _, v := range victims {
		if s.storage != nil {
			// A missing object is the outcome we wanted; losing the row
			// would be worse than leaking one file, so a delete failure
			// leaves the job completed and it is retried next sweep.
			if err := s.storage.Delete(ctx, v.path); err != nil {
				continue
			}
		}
		if _, err := s.pg.Pool.Exec(ctx, `
			UPDATE export_jobs SET status = 'expired', storage_path = NULL, sha256 = NULL
			WHERE id = $1::uuid AND status = 'completed'`, v.id); err != nil {
			return swept, err
		}
		swept++
	}
	return swept, nil
}

// RunExportSweeper reaps lapsed leases and expires overdue archives on a
// ticker. Meant to be wrapped in leader election by the caller.
func (s *Service) RunExportSweeper(ctx context.Context, every time.Duration, log *slog.Logger) {
	if every <= 0 {
		every = time.Hour
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if n, err := s.ReapExports(ctx); err != nil {
				log.Error("reap exports", "error", err)
			} else if n > 0 {
				log.Info("re-queued exports whose worker stopped", "count", n)
			}
			if n, err := s.SweepExportArchives(ctx); err != nil {
				log.Error("sweep export archives", "error", err)
			} else if n > 0 {
				log.Info("expired export archives", "count", n)
			}
		}
	}
}
