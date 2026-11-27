package meetings

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

// backgroundTimeout bounds the work done after a meeting is accepted: a long
// recording can take many minutes to transcribe.
const backgroundTimeout = 40 * time.Minute

// StartFromTranscript saves the meeting at once, with status "processing", and
// builds its minutes in the background. The web request returns in
// milliseconds however long the transcript is; the page polls the meeting until
// it is ready.
func (s *Service) StartFromTranscript(ctx context.Context, orgID, userID uuid.UUID, title, transcript string) (*Meeting, error) {
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		return nil, ErrEmptyTranscript
	}
	title = defaultTitle(title)
	id, created, err := s.insertPlaceholder(ctx, orgID, userID, title, transcript)
	if err != nil {
		return nil, err
	}
	s.background(ctx, orgID, id, func(bg context.Context) error {
		_, err := s.finish(bg, orgID, userID, id, title, transcript)
		return err
	}, nil)
	return placeholderMeeting(id, title, created), nil
}

// StartFromAudio saves the meeting at once, then transcribes the recording and
// builds the minutes in the background. done is called when the background
// work no longer needs the file at filePath (the caller removes it there).
func (s *Service) StartFromAudio(ctx context.Context, orgID, userID uuid.UUID, title, filePath string, done func()) (*Meeting, error) {
	if s.transcriber == nil {
		return nil, ErrTranscriptionUnavailable
	}
	title = defaultTitle(title)
	id, created, err := s.insertPlaceholder(ctx, orgID, userID, title, "")
	if err != nil {
		return nil, err
	}
	s.background(ctx, orgID, id, func(bg context.Context) error {
		resp, err := s.transcriber.Transcribe(bg, aiProviders.TranscribeRequest{FilePath: filePath})
		if err != nil {
			return fmt.Errorf("transcription failed: %w", err)
		}
		text := strings.TrimSpace(resp.Text)
		if text == "" {
			return fmt.Errorf("no speech could be transcribed from this recording")
		}
		_, err = s.finish(bg, orgID, userID, id, title, text)
		return err
	}, done)
	return placeholderMeeting(id, title, created), nil
}

func defaultTitle(title string) string {
	if strings.TrimSpace(title) == "" {
		return "Meeting on " + time.Now().Format("Jan 2, 2006")
	}
	return strings.TrimSpace(title)
}

func placeholderMeeting(id uuid.UUID, title string, created time.Time) *Meeting {
	return &Meeting{
		ID: id.String(), Title: title, Status: "processing", CreatedAt: created,
		HeldOn: created.Format("2006-01-02"), Decisions: []string{},
	}
}

func (s *Service) insertPlaceholder(ctx context.Context, orgID, userID uuid.UUID, title, transcript string) (uuid.UUID, time.Time, error) {
	var id uuid.UUID
	var created time.Time
	err := s.pg.Pool.QueryRow(ctx, `
		INSERT INTO meetings (org_id, title, transcript, created_by, status)
		VALUES ($1, $2, $3, $4, 'processing')
		RETURNING id, created_at`, orgID, title, transcript, userID).Scan(&id, &created)
	if err != nil {
		return uuid.Nil, time.Time{}, fmt.Errorf("failed to save meeting: %w", err)
	}
	return id, created, nil
}

// background runs work detached from the request that started it. A failure is
// written on the meeting (status "failed" with the reason) so the page can show
// it; nothing is left "processing" forever.
func (s *Service) background(ctx context.Context, orgID, meetingID uuid.UUID, work func(context.Context) error, done func()) {
	bg, cancel := context.WithTimeout(postgres.WithOrgID(context.WithoutCancel(ctx), orgID), backgroundTimeout) // #nosec G118 -- detached background work intentionally outlives the request
	go func() {
		defer cancel()
		if done != nil {
			defer done()
		}
		defer func() {
			if r := recover(); r != nil {
				slog.Error("meeting processing panicked", "meeting_id", meetingID, "panic", r)
				s.markFailed(orgID, meetingID, "Processing stopped unexpectedly.")
			}
		}()
		if err := work(bg); err != nil {
			slog.Warn("meeting processing failed", "meeting_id", meetingID, "error", err)
			s.markFailed(orgID, meetingID, describeMeetingErr(err))
		}
	}()
}

func (s *Service) markFailed(orgID, meetingID uuid.UUID, reason string) {
	ctx, cancel := context.WithTimeout(postgres.WithOrgID(context.Background(), orgID), 30*time.Second)
	defer cancel()
	if _, err := s.pg.Pool.Exec(ctx, `
		UPDATE meetings SET status = 'failed', error = $3
		WHERE id = $1 AND org_id = $2 AND status = 'processing'`, meetingID, orgID, reason); err != nil {
		slog.Warn("could not record a meeting failure", "meeting_id", meetingID, "error", err)
	}
}

// describeMeetingErr is describeErr for the transcription and saving steps.
func describeMeetingErr(err error) string {
	msg := err.Error()
	if strings.HasPrefix(msg, "no speech") {
		return "No speech could be heard in this recording."
	}
	if strings.HasPrefix(msg, "transcription failed") {
		return "The recording could not be transcribed. " + describeErr(err)
	}
	return describeErr(err)
}
