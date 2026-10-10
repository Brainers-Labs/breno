package importer

import (
	"context"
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

// Import job lifecycle. The queue mirrors export_jobs (095) and
// processing_jobs (089): one leasing idiom in the codebase, not three.
const (
	ImportQueued    = "queued"
	ImportRunning   = "running"
	ImportCompleted = "completed"
	ImportFailed    = "failed"
	ImportCancelled = "cancelled"

	// ImportLease is longer than an export's: an import reads an archive and
	// then ingests every item through the full pipeline, which for a vault of
	// thousands of notes is the slowest thing this service does.
	ImportLease = 15 * time.Minute
	// ImportRetention is how long the uploaded archive is kept. It is only
	// needed while the worker reads it, so this is generous.
	ImportRetention = 7 * 24 * time.Hour
	// ImportMaxAttempts bounds retries.
	ImportMaxAttempts = 3

	// Rate limits. Importing is billed as ingestion is (per page), so the
	// limits are about loops, not cost.
	maxRunningImportsPerUser = 2
	maxImportsPerDayPerUser  = 10
)

var (
	// ErrTooManyImports: the caller is at the concurrent or daily limit.
	ErrTooManyImports = errors.New("you already have imports running — wait for one to finish")
	// ErrImportGone: the job does not exist or is not the caller's. One answer
	// for both, so job ids cannot be probed.
	ErrImportGone = errors.New("import not found")
	// ErrImportNotConfigured: the service was built without the pieces an
	// import needs. Reported rather than half-done.
	ErrImportNotConfigured = errors.New("imports are not configured on this deployment")
	// ErrNotWorkspaceManager: seeing the whole workspace's imports is an
	// administrative read, like the workspace export listing.
	ErrNotWorkspaceManager = errors.New("only workspace admins can see every import in the workspace")
)

// Job is one row of import_jobs, and after it finishes, the report.
type Job struct {
	ID             string          `json:"id"`
	OrgID          string          `json:"org_id"`
	RequestedBy    string          `json:"requested_by"`
	Format         string          `json:"format"`
	DetectedFormat string          `json:"detected_format,omitempty"`
	Filename       string          `json:"filename"`
	Bytes          int64           `json:"bytes"`
	Status         string          `json:"status"`
	Progress       json.RawMessage `json:"progress"`
	ItemCount      int             `json:"item_count"`
	CreatedCount   int             `json:"created_count"`
	UpdatedCount   int             `json:"updated_count"`
	SkippedCount   int             `json:"skipped_count"`
	FailedCount    int             `json:"failed_count"`
	Warnings       []string        `json:"warnings"`
	Error          string          `json:"error,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	ExpiresAt      *time.Time      `json:"expires_at,omitempty"`
	Attempts       int             `json:"attempts"`

	storagePath *string
}

// StoragePath is where the uploaded archive is kept while the worker reads it.
func (j *Job) StoragePath() string {
	if j.storagePath == nil {
		return ""
	}
	return *j.storagePath
}

const jobCols = `id::text, org_id::text, requested_by::text, format, COALESCE(detected_format,''),
	filename, bytes, status, progress, item_count, created_count, updated_count, skipped_count,
	failed_count, warnings, COALESCE(error,''), created_at, started_at, finished_at, expires_at,
	attempts, storage_path`

func scanJob(row interface{ Scan(...any) error }) (*Job, error) {
	j := &Job{}
	err := row.Scan(&j.ID, &j.OrgID, &j.RequestedBy, &j.Format, &j.DetectedFormat,
		&j.Filename, &j.Bytes, &j.Status, &j.Progress, &j.ItemCount, &j.CreatedCount,
		&j.UpdatedCount, &j.SkippedCount, &j.FailedCount, &j.Warnings, &j.Error,
		&j.CreatedAt, &j.StartedAt, &j.FinishedAt, &j.ExpiresAt, &j.Attempts, &j.storagePath)
	if err != nil {
		return nil, err
	}
	if j.Warnings == nil {
		j.Warnings = []string{}
	}
	return j, nil
}

// Upload stores an import's bytes and queues the job that will read them.
//
// The bytes go to object storage rather than into the row: a vault is an
// archive, and the worker needs to seek around in it (checksums, members by
// name), which a bytea column cannot offer without holding the whole thing in
// memory.
func (s *Service) Upload(ctx context.Context, caller access.Caller, filename, format string, body io.Reader) (*Job, error) {
	if s.storage == nil || s.ingest == nil || s.pg == nil {
		return nil, ErrImportNotConfigured
	}
	if caller.OrgID == "" || caller.UserID == "" {
		return nil, ErrImportGone
	}
	if format == "" {
		format = FormatAuto
	}
	if !ValidFormat(format) {
		return nil, fmt.Errorf("unknown import format %q", format)
	}
	if err := s.checkLimits(ctx, caller); err != nil {
		return nil, err
	}

	path := fmt.Sprintf("imports/%s/%s", caller.OrgID, uuid.NewString())
	n, err := s.storage.Save(ctx, path, io.LimitReader(body, MaxArchiveBytes+1))
	if err != nil {
		return nil, fmt.Errorf("store upload: %w", err)
	}
	if n > MaxArchiveBytes {
		_ = s.storage.Delete(ctx, path)
		return nil, fmt.Errorf("archive is larger than %d bytes", MaxArchiveBytes)
	}

	job, err := scanJob(s.pg.Pool.QueryRow(ctx, `
		INSERT INTO import_jobs (org_id, requested_by, format, filename, storage_path, bytes)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING `+jobCols,
		caller.OrgID, caller.UserID, format, SafeEntryName(filename), path, n))
	if err != nil {
		// The row is the only thing that would have kept this object
		// reachable, so a row that could not be written takes the object
		// with it rather than leaving it to the sweeper.
		_ = s.storage.Delete(ctx, path)
		return nil, fmt.Errorf("create import job: %w", err)
	}
	return job, nil
}

// checkLimits enforces the concurrent ceiling and the rolling daily allowance.
func (s *Service) checkLimits(ctx context.Context, caller access.Caller) error {
	var running, today int
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE status IN ('queued','running')),
		  COUNT(*) FILTER (WHERE created_at > CURRENT_TIMESTAMP - INTERVAL '24 hours')
		FROM import_jobs WHERE requested_by = $1::uuid`, caller.UserID).Scan(&running, &today)
	if err != nil {
		return fmt.Errorf("check import limits: %w", err)
	}
	if running >= maxRunningImportsPerUser || today >= maxImportsPerDayPerUser {
		return ErrTooManyImports
	}
	return nil
}

// ListJobs returns the caller's own imports, newest first. An admin may ask for
// the workspace's imports instead of only their own. The manager check is here
// rather than in the handler so no caller of this method can skip it.
func (s *Service) ListJobs(ctx context.Context, caller access.Caller, allWorkspace bool) ([]*Job, error) {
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
		SELECT `+jobCols+` FROM import_jobs
		WHERE org_id = $1::uuid AND (requested_by = $2::uuid OR $3)
		ORDER BY created_at DESC LIMIT 100`, caller.OrgID, caller.UserID, allWorkspace)
	if err != nil {
		return nil, fmt.Errorf("list import jobs: %w", err)
	}
	defer rows.Close()
	var out []*Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// GetJob returns one job the caller may see. A job that is not theirs and that
// they did not ask to see in the workspace listing is reported as gone.
func (s *Service) GetJob(ctx context.Context, caller access.Caller, id string, allWorkspace bool) (*Job, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrImportGone
	}
	if allWorkspace {
		ok, err := s.isWorkspaceManager(ctx, caller)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrNotWorkspaceManager
		}
	}
	j, err := scanJob(s.pg.Pool.QueryRow(ctx, `
		SELECT `+jobCols+` FROM import_jobs
		WHERE id = $1::uuid AND org_id = $2::uuid AND (requested_by = $3::uuid OR $4)`,
		id, caller.OrgID, caller.UserID, allWorkspace))
	if err != nil {
		return nil, ErrImportGone
	}
	return j, nil
}

// isWorkspaceManager reports whether the caller administers the workspace. A
// caller with no membership is not a manager, and that is not an error.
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
		return false, nil
	}
	switch role {
	case "owner", "admin", "super_admin":
		return true, nil
	default:
		return false, nil
	}
}

// CancelJob stops a job that has not finished, or discards a finished one's
// uploaded archive. The row stays either way: it is the report.
func (s *Service) CancelJob(ctx context.Context, caller access.Caller, id string) error {
	j, err := s.GetJob(ctx, caller, id, false)
	if err != nil {
		return err
	}
	if j.RequestedBy != caller.UserID {
		return ErrImportGone
	}
	switch j.Status {
	case ImportQueued, ImportRunning:
		_, err = s.pg.Pool.Exec(ctx, `
			UPDATE import_jobs
			SET status = 'cancelled', finished_at = CURRENT_TIMESTAMP,
			    lease_expires_at = NULL, progress = '{}'::jsonb,
			    storage_path = NULL, bytes = 0
			WHERE id = $1::uuid AND status IN ('queued','running')`, j.ID)
		if err == nil && j.storagePath != nil && s.storage != nil {
			_ = s.storage.Delete(ctx, *j.storagePath)
		}
		return err
	default:
		if j.storagePath != nil && s.storage != nil {
			_ = s.storage.Delete(ctx, *j.storagePath)
		}
		_, err = s.pg.Pool.Exec(ctx, `
			UPDATE import_jobs SET storage_path = NULL, expires_at = NULL
			WHERE id = $1::uuid`, j.ID)
		return err
	}
}

// --- worker --------------------------------------------------------------

// RunImportWorkers runs a small pool of import workers until ctx ends. Jobs are
// claimed with SKIP LOCKED under a lease, so every replica may run a pool.
func (s *Service) RunImportWorkers(ctx context.Context, workers int, log *slog.Logger) {
	if workers < 1 {
		workers = 1
	}
	for i := 0; i < workers; i++ {
		go s.importWorkerLoop(ctx, log)
	}
}

func (s *Service) importWorkerLoop(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for {
				claimed, err := s.runOneImport(ctx, log)
				if err != nil {
					log.Error("import worker", "error", err)
					break
				}
				if !claimed {
					break
				}
			}
		}
	}
}

// claimJob takes the oldest due job, or reports false when none is due.
func (s *Service) claimJob(ctx context.Context) (*Job, error) {
	tx, err := s.pg.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	job, err := scanJob(tx.QueryRow(ctx, `
		SELECT `+jobCols+` FROM import_jobs
		WHERE status = 'queued' AND next_attempt_at <= CURRENT_TIMESTAMP
		ORDER BY created_at
		LIMIT 1
		FOR UPDATE SKIP LOCKED`))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE import_jobs
		SET status = 'running', attempts = attempts + 1,
		    started_at = COALESCE(started_at, CURRENT_TIMESTAMP),
		    lease_expires_at = CURRENT_TIMESTAMP + $2::interval, error = NULL
		WHERE id = $1::uuid`, job.ID, ImportLease.String()); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	job.Status = ImportRunning
	job.Attempts++
	return job, nil
}

func (s *Service) runOneImport(ctx context.Context, log *slog.Logger) (bool, error) {
	job, err := s.claimJob(ctx)
	if err != nil || job == nil {
		return false, err
	}
	if err := s.executeImport(ctx, job, log); err != nil {
		log.Error("import failed", "job", job.ID, "error", err)
		if ferr := s.failJob(ctx, job, err); ferr != nil {
			return true, ferr
		}
		return true, nil
	}
	return true, nil
}

// executeImport reads the archive and turns it into items.
func (s *Service) executeImport(ctx context.Context, job *Job, log *slog.Logger) error {
	if s.storage == nil || job.storagePath == nil {
		return services.Permanent(errors.New("the uploaded archive is no longer available"))
	}
	orgUUID, err := uuid.Parse(job.OrgID)
	if err != nil {
		return services.Permanent(fmt.Errorf("bad org id on job %s: %w", job.ID, err))
	}
	ctx = postgres.WithOrgID(ctx, orgUUID)

	caller := access.Caller{OrgID: job.OrgID, UserID: job.RequestedBy}

	rc, err := s.storage.Get(ctx, *job.storagePath)
	if err != nil {
		return fmt.Errorf("open upload: %w", err)
	}
	defer rc.Close()

	spool, err := spoolToTemp(rc)
	if err != nil {
		return err
	}
	defer spool.Close()

	var archive *Archive
	if spool.IsZip() {
		zr, err := NewReader(spool.File(), spool.Size())
		if err != nil {
			// A malformed archive will not become readable on a retry.
			return services.Permanent(err)
		}
		archive, err = ReadZip(job.Format, zr)
		if err != nil {
			return services.Permanent(err)
		}
	} else {
		data, err := spool.Bytes()
		if err != nil {
			return err
		}
		archive, err = ReadFile(job.Format, job.Filename, data)
		if err != nil {
			return services.Permanent(err)
		}
	}
	job.DetectedFormat = archive.Format
	if err := s.setProgress(ctx, job.ID, map[string]any{
		"phase": "reading", "format": archive.Format, "items_total": len(archive.Items),
	}); err != nil {
		log.Warn("could not record import progress", "job", job.ID, "error", err)
	}

	report, err := s.materialise(ctx, job, caller, archive, log)
	if err != nil {
		return err
	}
	if err := s.completeJob(ctx, job, archive, report); err != nil {
		return err
	}
	log.Info("import completed", "job", job.ID, "format", archive.Format,
		"created", report.Created, "updated", report.Updated, "skipped", report.Skipped, "failed", report.Failed)
	return nil
}

func (s *Service) setProgress(ctx context.Context, id string, progress map[string]any) error {
	b, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	_, err = s.pg.Pool.Exec(ctx, `
		UPDATE import_jobs SET progress = $2::jsonb, lease_expires_at = CURRENT_TIMESTAMP + $3::interval
		WHERE id = $1::uuid`, id, string(b), ImportLease.String())
	return err
}

// completeJob writes the report and clears the uploaded archive's retention.
func (s *Service) completeJob(ctx context.Context, job *Job, a *Archive, r *Report) error {
	warnings, err := json.Marshal(r.Warnings)
	if err != nil {
		return err
	}
	_, err = s.pg.Pool.Exec(ctx, `
		UPDATE import_jobs
		SET status = 'completed', detected_format = $2, item_count = $3, created_count = $4,
		    updated_count = $5, skipped_count = $6, failed_count = $7, warnings = $8::jsonb,
		    finished_at = CURRENT_TIMESTAMP, expires_at = CURRENT_TIMESTAMP + $9::interval,
		    lease_expires_at = NULL, progress = '{}'::jsonb, error = NULL
		WHERE id = $1::uuid`,
		job.ID, a.Format, len(a.Items), r.Created, r.Updated, r.Skipped, r.Failed,
		string(warnings), ImportRetention.String())
	return err
}

// failJob records the failure, re-queueing with backoff while attempts remain.
func (s *Service) failJob(ctx context.Context, job *Job, cause error) error {
	if services.IsPermanent(cause) || job.Attempts >= ImportMaxAttempts {
		_, err := s.pg.Pool.Exec(ctx, `
			UPDATE import_jobs SET status = 'failed', error = $2, finished_at = CURRENT_TIMESTAMP,
			       lease_expires_at = NULL
			WHERE id = $1::uuid`, job.ID, cause.Error())
		return err
	}
	backoff := services.Backoff(job.Attempts, 30*time.Second, 30*time.Minute)
	_, err := s.pg.Pool.Exec(ctx, `
		UPDATE import_jobs
		SET status = 'queued', error = $2, lease_expires_at = NULL,
		    next_attempt_at = CURRENT_TIMESTAMP + $3::interval
		WHERE id = $1::uuid`, job.ID, cause.Error(), backoff.String())
	return err
}

// ReapJobs returns jobs whose worker died mid-import to the queue, or fails
// them once attempts are exhausted.
func (s *Service) ReapJobs(ctx context.Context) (int, error) {
	tag, err := s.pg.Pool.Exec(ctx, `
		UPDATE import_jobs
		SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'queued' END,
		    finished_at = CASE WHEN attempts >= max_attempts THEN CURRENT_TIMESTAMP ELSE NULL END,
		    error = COALESCE(error, 'import worker stopped before finishing'),
		    lease_expires_at = NULL
		WHERE status = 'running' AND lease_expires_at IS NOT NULL
		  AND lease_expires_at < CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// SweepUploads deletes uploaded archives past their retention. The job rows
// stay — they are the report, and they hold no archive bytes.
func (s *Service) SweepUploads(ctx context.Context) (int, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id::text, storage_path FROM import_jobs
		WHERE storage_path IS NOT NULL AND expires_at IS NOT NULL
		  AND expires_at < CURRENT_TIMESTAMP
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
			if err := s.storage.Delete(ctx, v.path); err != nil {
				continue // retried next sweep; leaking one file beats losing the row
			}
		}
		if _, err := s.pg.Pool.Exec(ctx, `
			UPDATE import_jobs SET storage_path = NULL, bytes = 0, expires_at = NULL
			WHERE id = $1::uuid`, v.id); err != nil {
			return swept, err
		}
		swept++
	}
	return swept, nil
}

// RunImportSweeper reaps lapsed leases and expires overdue uploads on a ticker.
func (s *Service) RunImportSweeper(ctx context.Context, every time.Duration, log *slog.Logger) {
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
			if n, err := s.ReapJobs(ctx); err != nil {
				log.Error("reap imports", "error", err)
			} else if n > 0 {
				log.Info("re-queued imports whose worker stopped", "count", n)
			}
			if n, err := s.SweepUploads(ctx); err != nil {
				log.Error("sweep import uploads", "error", err)
			} else if n > 0 {
				log.Info("swept import uploads", "count", n)
			}
		}
	}
}
