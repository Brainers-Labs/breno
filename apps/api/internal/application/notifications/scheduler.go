package notifications

import (
	"context"
	"log/slog"
	"time"
)

// Scheduler periodically calls Service.DeliverDue — the actual "fire it when
// the time is due" half of a scheduled notification. A 30s tick is frequent
// enough that a reminder fires close to its due time without needing a
// precise per-row timer (which the connector scheduler's in-memory-map
// approach uses for its own fixed-interval polling, but that pattern isn't
// DB-backed and wouldn't survive a restart — this one re-derives "what's
// due" from the database every tick, so a restart just resumes on the next
// tick with no lost or duplicated work).
type Scheduler struct {
	svc    *Service
	log    *slog.Logger
	ticker *time.Ticker
	stop   chan struct{}
}

func NewScheduler(svc *Service, log *slog.Logger) *Scheduler {
	return &Scheduler{svc: svc, log: log, stop: make(chan struct{})}
}

func (s *Scheduler) Start() {
	s.ticker = time.NewTicker(30 * time.Second)
	go func() {
		for {
			select {
			case <-s.stop:
				return
			case <-s.ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				n, err := s.svc.DeliverDue(ctx)
				cancel()
				if err != nil {
					s.log.Warn("notification scheduler: DeliverDue failed", slog.Any("error", err))
				} else if n > 0 {
					s.log.Info("notification scheduler: delivered due notifications", slog.Int("count", n))
				}
			}
		}
	}()
}

func (s *Scheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.stop)
}
