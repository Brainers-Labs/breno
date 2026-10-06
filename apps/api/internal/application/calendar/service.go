package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/infrastructure/database/postgres"
	"github.com/google/uuid"
)

var (
	ErrEventNotFound = errors.New("calendar event not found")
	ErrInvalidTimes  = errors.New("end time must be after start time")
	ErrMissingTitle  = errors.New("event title is required")
)

type CalendarEvent struct {
	ID          string    `json:"id"`
	OrgID       string    `json:"org_id"`
	UserID      string    `json:"user_id"`
	Provider    string    `json:"provider"`
	ExternalID  string    `json:"external_id,omitempty"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Location    string    `json:"location,omitempty"`
	MeetingURL  string    `json:"meeting_url,omitempty"`
	Attendees   []string  `json:"attendees"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CreateEventRequest struct {
	Provider    string    `json:"provider,omitempty"`
	ExternalID  string    `json:"external_id,omitempty"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Location    string    `json:"location,omitempty"`
	MeetingURL  string    `json:"meeting_url,omitempty"`
	Attendees   []string  `json:"attendees,omitempty"`
	Status      string    `json:"status,omitempty"`
}

type Service struct {
	pg *postgres.Client
}

func NewService(pg *postgres.Client) *Service {
	return &Service{pg: pg}
}

// CreateEvent saves a new calendar event (manual, zoom, or webhook).
func (s *Service) CreateEvent(ctx context.Context, orgID, userID uuid.UUID, req CreateEventRequest) (*CalendarEvent, error) {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return nil, ErrMissingTitle
	}
	if req.EndTime.Before(req.StartTime) || req.EndTime.Equal(req.StartTime) {
		return nil, ErrInvalidTimes
	}
	if req.Provider == "" {
		req.Provider = "manual"
	}
	if req.Status == "" {
		req.Status = "confirmed"
	}
	if req.Attendees == nil {
		req.Attendees = []string{}
	}

	attendeesJSON, _ := json.Marshal(req.Attendees)
	eventID := uuid.New()
	now := time.Now().UTC()

	_, err := s.pg.Pool.Exec(ctx, `
		INSERT INTO calendar_events (
			id, org_id, user_id, provider, external_id, title, description,
			start_time, end_time, location, meeting_url, attendees, status, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)`,
		eventID, orgID, userID, req.Provider, req.ExternalID, req.Title, req.Description,
		req.StartTime, req.EndTime, req.Location, req.MeetingURL, attendeesJSON, req.Status, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create calendar event: %w", err)
	}

	return &CalendarEvent{
		ID:          eventID.String(),
		OrgID:       orgID.String(),
		UserID:      userID.String(),
		Provider:    req.Provider,
		ExternalID:  req.ExternalID,
		Title:       req.Title,
		Description: req.Description,
		StartTime:   req.StartTime,
		EndTime:     req.EndTime,
		Location:    req.Location,
		MeetingURL:  req.MeetingURL,
		Attendees:   req.Attendees,
		Status:      req.Status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// ListEventsForDay returns events occurring on a specific local/UTC calendar day.
func (s *Service) ListEventsForDay(ctx context.Context, orgID, userID uuid.UUID, date time.Time) ([]CalendarEvent, error) {
	startOfDay := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location()).UTC()
	endOfDay := startOfDay.Add(24 * time.Hour)
	return s.ListEventsRange(ctx, orgID, userID, startOfDay, endOfDay)
}

// ListEventsRange returns events overlapping with the [start, end) interval for the user.
func (s *Service) ListEventsRange(ctx context.Context, orgID, userID uuid.UUID, start, end time.Time) ([]CalendarEvent, error) {
	rows, err := s.pg.Pool.Query(ctx, `
		SELECT id, org_id, user_id, provider, external_id, title, description,
		       start_time, end_time, location, meeting_url, attendees, status, created_at, updated_at
		FROM calendar_events
		WHERE user_id = $1 AND status != 'cancelled'
		  AND start_time < $3 AND end_time > $2
		ORDER BY start_time ASC`, userID, start, end)
	if err != nil {
		return nil, fmt.Errorf("failed to list calendar events: %w", err)
	}
	defer rows.Close()

	events := make([]CalendarEvent, 0)
	for rows.Next() {
		var e CalendarEvent
		var attendeesJSON []byte
		var extID *string
		if err := rows.Scan(
			&e.ID, &e.OrgID, &e.UserID, &e.Provider, &extID, &e.Title, &e.Description,
			&e.StartTime, &e.EndTime, &e.Location, &e.MeetingURL, &attendeesJSON, &e.Status,
			&e.CreatedAt, &e.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if extID != nil {
			e.ExternalID = *extID
		}
		if len(attendeesJSON) > 0 {
			_ = json.Unmarshal(attendeesJSON, &e.Attendees)
		}
		if e.Attendees == nil {
			e.Attendees = []string{}
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// GetEvent fetches a single event by ID scoped to the user.
func (s *Service) GetEvent(ctx context.Context, orgID, userID, eventID uuid.UUID) (*CalendarEvent, error) {
	var e CalendarEvent
	var attendeesJSON []byte
	var extID *string
	err := s.pg.Pool.QueryRow(ctx, `
		SELECT id, org_id, user_id, provider, external_id, title, description,
		       start_time, end_time, location, meeting_url, attendees, status, created_at, updated_at
		FROM calendar_events
		WHERE id = $1 AND user_id = $2`, eventID, userID).Scan(
		&e.ID, &e.OrgID, &e.UserID, &e.Provider, &extID, &e.Title, &e.Description,
		&e.StartTime, &e.EndTime, &e.Location, &e.MeetingURL, &attendeesJSON, &e.Status,
		&e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, ErrEventNotFound
	}
	if extID != nil {
		e.ExternalID = *extID
	}
	if len(attendeesJSON) > 0 {
		_ = json.Unmarshal(attendeesJSON, &e.Attendees)
	}
	if e.Attendees == nil {
		e.Attendees = []string{}
	}
	return &e, nil
}

// DeleteEvent soft-cancels or deletes an event.
func (s *Service) DeleteEvent(ctx context.Context, orgID, userID, eventID uuid.UUID) error {
	ct, err := s.pg.Pool.Exec(ctx, `
		DELETE FROM calendar_events WHERE id = $1 AND user_id = $2`, eventID, userID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrEventNotFound
	}
	return nil
}

// UpsertSyncedEvents inserts or updates events synced from an external provider (Google / Outlook).
func (s *Service) UpsertSyncedEvents(ctx context.Context, orgID, userID uuid.UUID, provider string, events []CreateEventRequest) (int, error) {
	upserted := 0
	for _, req := range events {
		if req.Title == "" || req.ExternalID == "" {
			continue
		}
		if req.EndTime.Before(req.StartTime) || req.EndTime.Equal(req.StartTime) {
			continue
		}
		attendeesJSON, _ := json.Marshal(req.Attendees)
		now := time.Now().UTC()

		_, err := s.pg.Pool.Exec(ctx, `
			INSERT INTO calendar_events (
				id, org_id, user_id, provider, external_id, title, description,
				start_time, end_time, location, meeting_url, attendees, status, created_at, updated_at
			) VALUES (
				gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13
			) ON CONFLICT (org_id, provider, external_id) DO UPDATE SET
				title = EXCLUDED.title,
				description = EXCLUDED.description,
				start_time = EXCLUDED.start_time,
				end_time = EXCLUDED.end_time,
				location = EXCLUDED.location,
				meeting_url = EXCLUDED.meeting_url,
				attendees = EXCLUDED.attendees,
				status = EXCLUDED.status,
				updated_at = EXCLUDED.updated_at`,
			orgID, userID, provider, req.ExternalID, req.Title, req.Description,
			req.StartTime, req.EndTime, req.Location, req.MeetingURL, attendeesJSON, req.Status, now)
		if err == nil {
			upserted++
		}
	}
	return upserted, nil
}
