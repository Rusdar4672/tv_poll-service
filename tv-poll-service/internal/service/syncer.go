package service

import (
	"context"
	"log/slog"
	"time"
)

type Syncer struct {
	svc      *PollService
	interval time.Duration
	log      *slog.Logger
}

func NewSyncer(svc *PollService, interval time.Duration, log *slog.Logger) *Syncer {
	if log == nil {
		log = slog.Default()
	}
	return &Syncer{svc: svc, interval: interval, log: log}
}

func (s *Syncer) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	s.sync(ctx)
	for {
		select {
		case <-ctx.Done():
			s.sync(context.Background())
			return
		case <-ticker.C:
			s.sync(ctx)
		}
	}
}

func (s *Syncer) sync(ctx context.Context) {
	if err := s.svc.PersistSnapshots(ctx); err != nil {
		s.log.Error("vote snapshot sync failed", "err", err)
		return
	}
	s.log.Debug("vote snapshots synced")
}
