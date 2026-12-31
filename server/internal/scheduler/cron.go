package scheduler

import (
	"context"
	"log/slog"

	"github.com/robfig/cron/v3"

	"uniworker/internal/db"
	"uniworker/internal/runtime"
)

// Scheduler runs owner-scoped plans and backups.
type Scheduler struct {
	cron   *cron.Cron
	store  *db.Store
	engine *runtime.Engine
}

func New(store *db.Store, engine *runtime.Engine) *Scheduler {
	return &Scheduler{
		cron:   cron.New(),
		store:  store,
		engine: engine,
	}
}

func (s *Scheduler) Start(ctx context.Context) error {
	// Legacy routines have no authorizing principal. Never impersonate the administrator.
	count := 1
	if s.store.Driver == "sqlite" && s.engine.Cfg != nil && s.engine.Cfg.BackupDir != "" && s.engine.Cfg.BackupCron != "" {
		bDir := s.engine.Cfg.BackupDir
		retain := s.engine.Cfg.BackupRetainCount
		if _, err := s.cron.AddFunc(s.engine.Cfg.BackupCron, func() {
			p, err := s.store.BackupSQLite(context.Background(), bDir, retain)
			if err != nil {
				slog.Warn("scheduled sqlite backup failed", "err", err)
			} else {
				slog.Info("scheduled sqlite backup completed", "path", p)
			}
		}); err == nil {
			count++
		}
	}
	if _, err := s.cron.AddFunc("* * * * *", cron.SkipIfStillRunning(cron.DefaultLogger)(cron.FuncJob(s.tick)).Run); err != nil {
		return err
	}
	s.cron.Start()
	slog.Info("routine scheduler started", "jobs", count)
	return nil
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
}
