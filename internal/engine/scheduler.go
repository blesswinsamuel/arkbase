package engine

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/robfig/cron/v3"
	"github.com/rs/zerolog/log"
)

type Scheduler struct {
	cfg     *config.Config
	runner  *Runner
	cron    *cron.Cron
	jobsMu  sync.RWMutex
	entryID map[string]cron.EntryID
}

func NewScheduler(cfg *config.Config, runner *Runner) (*Scheduler, error) {
	c := cron.New()

	sched := &Scheduler{
		cfg:     cfg,
		runner:  runner,
		cron:    c,
		entryID: make(map[string]cron.EntryID),
	}

	for dbName, dbCfg := range cfg.Databases {
		if dbCfg.Schedule == "" {
			continue
		}

		name := dbName
		id, err := c.AddFunc(dbCfg.Schedule, func() {
			log.Info().Str("database", name).Msg("scheduled backup job triggered")
			if _, runErr := runner.RunBackup(context.Background(), name); runErr != nil {
				log.Error().Err(runErr).Str("database", name).Msg("scheduled backup job failed")
			}
		})
		if err != nil {
			log.Error().Err(err).Str("database", name).Str("schedule", dbCfg.Schedule).Msg("failed to register cron job")
			continue
		}

		sched.entryID[name] = id
		log.Info().Str("database", name).Str("schedule", dbCfg.Schedule).Msg("registered backup schedule")
	}

	if cfg.Server.HistoryRetentionDays > 0 {
		go func() {
			_, _ = runner.PruneHistory(context.Background())
		}()

		_, err := c.AddFunc("0 0 * * *", func() {
			log.Info().Msg("daily history retention cleanup triggered")
			if _, err := runner.PruneHistory(context.Background()); err != nil {
				log.Error().Err(err).Msg("history retention cleanup failed")
			}
		})
		if err != nil {
			log.Error().Err(err).Msg("failed to register history retention cron job")
		} else {
			log.Info().Int("retention_days", cfg.Server.HistoryRetentionDays).Msg("registered daily history retention cleanup job")
		}
	}

	return sched, nil
}

// maxScheduleInterval returns the longest gap between consecutive runs of a
// cron schedule. A schedule is not always evenly spaced (e.g. weekdays), so
// this is the widest gap an alert can treat as "one interval".
func maxScheduleInterval(spec string, now time.Time) (time.Duration, error) {
	schedule, err := cron.ParseStandard(spec)
	if err != nil {
		return 0, err
	}

	var widest time.Duration
	prev := schedule.Next(now)
	for range 10 {
		next := schedule.Next(prev)
		if next.IsZero() {
			break
		}
		widest = max(widest, next.Sub(prev))
		prev = next
	}
	if widest == 0 {
		return 0, fmt.Errorf("schedule %q has no upcoming runs", spec)
	}
	return widest, nil
}

func (s *Scheduler) Start() {
	s.cron.Start()
}

func (s *Scheduler) Stop() context.Context {
	return s.cron.Stop()
}

func (s *Scheduler) NextRun(dbName string) *time.Time {
	s.jobsMu.RLock()
	id, ok := s.entryID[dbName]
	s.jobsMu.RUnlock()
	if !ok {
		return nil
	}

	entry := s.cron.Entry(id)
	if !entry.Valid() || entry.Next.IsZero() {
		return nil
	}
	next := entry.Next
	return &next
}
