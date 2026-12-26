package engine

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/blesswinsamuel/arkbase/internal/engine/drivers"
	"github.com/blesswinsamuel/arkbase/internal/engine/encryption"
	"github.com/blesswinsamuel/arkbase/internal/engine/retention"
	"github.com/blesswinsamuel/arkbase/internal/engine/storage"
	"github.com/blesswinsamuel/arkbase/internal/notify"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

const defaultJobTimeout = 30 * time.Minute

type Runner struct {
	cfg          *config.Config
	store        *db.Store
	destinations map[string]storage.StorageTarget
	runningMu    sync.Mutex
	runningJobs  map[string]bool
	wg           sync.WaitGroup
}

func NewRunner(cfg *config.Config, store *db.Store) (*Runner, error) {
	targets := make(map[string]storage.StorageTarget)
	for name, destCfg := range cfg.Destinations {
		target, err := storage.NewStorageTarget(destCfg)
		if err != nil {
			return nil, fmt.Errorf("init storage %s: %w", name, err)
		}
		targets[name] = target
	}

	return &Runner{
		cfg:          cfg,
		store:        store,
		destinations: targets,
		runningJobs:  make(map[string]bool),
	}, nil
}

// CleanupTempDir removes any orphaned staging files left behind by a previous crash.
func (r *Runner) CleanupTempDir() {
	tempDir := filepath.Join(r.cfg.Server.DataDir, "tmp")
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Warn().Err(err).Str("dir", tempDir).Msg("failed to scan temp staging dir")
		}
		return
	}
	var removed int
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(tempDir, entry.Name())); err == nil {
			removed++
		}
	}
	if removed > 0 {
		log.Info().Int("count", removed).Str("dir", tempDir).Msg("cleaned up orphaned staging files")
	}
}

// RecoverStaleRuns marks every run left in 'running' state (including databases
// later removed from config) as failed.
func (r *Runner) RecoverStaleRuns(ctx context.Context) {
	marked, err := r.store.MarkStaleRunsFailed(ctx, "")
	if err != nil {
		log.Error().Err(err).Msg("failed to recover stale backup runs")
		return
	}
	if marked > 0 {
		log.Warn().Int64("count", marked).Msg("marked stale running backup runs as failed")
	}
}

// InitMetrics publishes configuration and history gauges at startup so alerts
// never go silent after a restart.
func (r *Runner) InitMetrics(ctx context.Context) {
	for dbName, dbCfg := range r.cfg.Databases {
		if dbCfg.Schedule != "" {
			interval, err := maxScheduleInterval(dbCfg.Schedule, time.Now())
			if err != nil {
				log.Error().Err(err).Str("database", dbName).Str("schedule", dbCfg.Schedule).Msg("failed to derive expected backup interval")
			} else {
				MetricBackupExpectedInterval.WithLabelValues(dbName).Set(interval.Seconds())
			}
		}

		lastSuccess, err := r.store.GetLastRunByStatus(ctx, dbName, "success")
		switch {
		case err != nil:
			log.Error().Err(err).Str("database", dbName).Msg("failed to load last successful backup run for metrics")
		case lastSuccess != nil:
			MetricLastSuccessTimestamp.WithLabelValues(dbName).Set(float64(lastSuccess.StartedAt.Unix()))
			MetricBackupSizeBytes.WithLabelValues(dbName).Set(float64(lastSuccess.SizeBytes))
		}

		runs, _, err := r.store.GetRecentRuns(ctx, 1, 0, dbName, "")
		if err != nil {
			log.Error().Err(err).Str("database", dbName).Msg("failed to load latest backup run for metrics")
			continue
		}
		if len(runs) == 0 {
			continue
		}
		if runs[0].Status == "success" {
			MetricLastRunSuccess.WithLabelValues(dbName).Set(1)
		} else {
			MetricLastRunSuccess.WithLabelValues(dbName).Set(0)
		}
	}
}

func (r *Runner) IsRunning(dbName string) bool {
	r.runningMu.Lock()
	defer r.runningMu.Unlock()
	return r.runningJobs[dbName]
}

// Wait blocks until all in-flight backup and restore jobs finish or ctx expires.
func (r *Runner) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *Runner) acquireJob(dbName string) bool {
	r.runningMu.Lock()
	defer r.runningMu.Unlock()
	if r.runningJobs[dbName] {
		return false
	}
	r.runningJobs[dbName] = true
	r.wg.Add(1)
	return true
}

func (r *Runner) releaseJob(dbName string) {
	r.runningMu.Lock()
	delete(r.runningJobs, dbName)
	r.runningMu.Unlock()
	r.wg.Done()
}

func jobTimeout(d time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return defaultJobTimeout
}

func (r *Runner) RunBackup(ctx context.Context, dbName string) (*db.Run, error) {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return nil, fmt.Errorf("database %q not found in config", dbName)
	}

	if !r.acquireJob(dbName) {
		return nil, fmt.Errorf("backup for database %q is already in progress", dbName)
	}
	defer r.releaseJob(dbName)

	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout(dbCfg.Timeout))
	defer cancel()

	runID := uuid.New().String()
	startTime := time.Now().UTC()
	var logBuf bytes.Buffer

	if marked, err := r.store.MarkStaleRunsFailed(jobCtx, dbName); err != nil {
		log.Error().Err(err).Str("database", dbName).Msg("failed to recover stale backup runs")
	} else if marked > 0 {
		log.Warn().Int64("count", marked).Str("database", dbName).Msg("marked stale running backup runs as failed")
	}

	log.Info().Str("run_id", runID).Str("database", dbName).Msg("starting backup run")
	fmt.Fprintf(&logBuf, "[%s] Starting backup for %s (engine: %s)\n", startTime.Format(time.RFC3339), dbName, dbCfg.Engine)

	if err := r.store.RecordStart(jobCtx, runID, dbName, dbCfg.Engine); err != nil {
		log.Error().Err(err).Msg("failed to record backup start in store")
	}

	driver, err := drivers.GetDriver(dbCfg.Engine)
	if err != nil {
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}

	tempDir := filepath.Join(r.cfg.Server.DataDir, "tmp")
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}

	dumpRawFile := filepath.Join(tempDir, fmt.Sprintf("%s-%s.raw", dbName, runID))
	defer os.Remove(dumpRawFile)

	rawF, err := os.Create(dumpRawFile)
	if err != nil {
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}

	dumpErr := driver.Dump(jobCtx, dbCfg, rawF, &logBuf)
	_ = rawF.Close()

	if dumpErr != nil {
		errMsg := fmt.Sprintf("dump error: %v", dumpErr)
		fmt.Fprintf(&logBuf, "[%s] ERROR: %s\n", time.Now().UTC().Format(time.RFC3339), errMsg)
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, errMsg, logBuf.String())
		return nil, dumpErr
	}

	rawFi, err := os.Stat(dumpRawFile)
	if err != nil {
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}
	rawSize := rawFi.Size()
	fmt.Fprintf(&logBuf, "[%s] Dump succeeded. Size: %d bytes (%.2f MB)\n", time.Now().UTC().Format(time.RFC3339), rawSize, float64(rawSize)/(1024*1024))

	timestampStr := startTime.Format("20060102-150405")
	successfulDests, failedDests := r.deliverDump(jobCtx, dbName, dbCfg, runID, timestampStr, dumpRawFile, rawSize, tempDir, &logBuf)

	duration := time.Since(startTime)
	if len(successfulDests) == 0 && len(dbCfg.Destinations) > 0 {
		errMsg := "all destination uploads failed"
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, rawSize, duration, successfulDests, errMsg, logBuf.String())
		return nil, fmt.Errorf("%s", errMsg)
	}

	if len(failedDests) > 0 {
		errMsg := fmt.Sprintf("destination uploads failed: %s", strings.Join(failedDests, "; "))
		fmt.Fprintf(&logBuf, "[%s] ERROR: %s\n", time.Now().UTC().Format(time.RFC3339), errMsg)
		r.recordFailure(context.Background(), runID, dbName, dbCfg.Engine, rawSize, duration, successfulDests, errMsg, logBuf.String())
		return nil, fmt.Errorf("%s", errMsg)
	}

	fmt.Fprintf(&logBuf, "[%s] Backup run finished successfully in %s\n", time.Now().UTC().Format(time.RFC3339), duration.Round(time.Millisecond))
	if err := r.store.RecordFinish(context.Background(), runID, "success", rawSize, duration, successfulDests, "", logBuf.String()); err != nil {
		log.Error().Err(err).Str("run_id", runID).Str("database", dbName).Msg("failed to record backup finish in store")
	}

	MetricBackupCount.WithLabelValues(dbName, "success").Inc()
	MetricBackupDuration.WithLabelValues(dbName).Observe(duration.Seconds())
	MetricLastSuccessTimestamp.WithLabelValues(dbName).Set(float64(time.Now().Unix()))
	MetricLastRunSuccess.WithLabelValues(dbName).Set(1)
	MetricBackupSizeBytes.WithLabelValues(dbName).Set(float64(rawSize))

	notify.DispatchNotifications(ctx, r.cfg.Notifications, notify.EventPayload{
		Event:        "success",
		DatabaseName: dbName,
		Engine:       dbCfg.Engine,
		SizeBytes:    rawSize,
		Duration:     duration,
		Destinations: successfulDests,
		Timestamp:    time.Now().UTC(),
	})

	return r.store.GetRun(context.Background(), runID)
}

// deliverDump uploads the staged dump to every configured destination and then
// enforces each destination's retention policy.
func (r *Runner) deliverDump(ctx context.Context, dbName string, dbCfg config.DatabaseConfig, runID, timestampStr, dumpRawFile string, rawSize int64, tempDir string, logBuf *bytes.Buffer) (succeeded, failures []string) {
	for _, destName := range dbCfg.Destinations {
		destCfg, ok := r.cfg.Destinations[destName]
		if !ok {
			log.Warn().Str("run_id", runID).Str("database", dbName).Str("destination", destName).Msg("destination not found in config")
			fmt.Fprintf(logBuf, "[%s] WARN: Destination %q not found in config\n", time.Now().UTC().Format(time.RFC3339), destName)
			failures = append(failures, fmt.Sprintf("%s: not found in config", destName))
			continue
		}

		target := r.destinations[destName]
		targetPath, err := interpolatePath(destCfg.Path, dbName, dbCfg.Engine, timestampStr)
		if err != nil {
			log.Error().Err(err).Str("run_id", runID).Str("database", dbName).Str("destination", destName).Msg("failed to interpolate destination path")
			fmt.Fprintf(logBuf, "[%s] ERROR: Path template for %s: %v\n", time.Now().UTC().Format(time.RFC3339), destName, err)
			failures = append(failures, fmt.Sprintf("%s: path template: %v", destName, err))
			continue
		}

		if err := r.uploadDump(ctx, destName, destCfg, target, targetPath, dbName, runID, dumpRawFile, rawSize, tempDir, logBuf); err != nil {
			log.Error().Err(err).Str("run_id", runID).Str("database", dbName).Str("destination", destName).Msg("failed uploading to destination")
			fmt.Fprintf(logBuf, "[%s] ERROR: failed uploading to %s: %v\n", time.Now().UTC().Format(time.RFC3339), destName, err)
			failures = append(failures, fmt.Sprintf("%s: %v", destName, err))
		} else {
			fmt.Fprintf(logBuf, "[%s] Upload to %q succeeded\n", time.Now().UTC().Format(time.RFC3339), destName)
			succeeded = append(succeeded, destName)
		}

		// Always prune even if this run's upload failed so full destinations can recover.
		r.pruneDestination(ctx, destName, destCfg, target, dbName, dbCfg.Engine, targetPath, logBuf)
	}
	return succeeded, failures
}

func (r *Runner) uploadDump(ctx context.Context, destName string, destCfg config.DestinationConfig, target storage.StorageTarget, targetPath, dbName, runID, dumpRawFile string, rawSize int64, tempDir string, logBuf *bytes.Buffer) error {
	uploadFile := dumpRawFile
	uploadSize := rawSize

	if destCfg.Encryption != nil && destCfg.Encryption.Enabled && destCfg.Encryption.Passphrase != "" {
		encryptedFile := filepath.Join(tempDir, fmt.Sprintf("%s-%s-%s.enc", dbName, destName, runID))
		defer os.Remove(encryptedFile)

		encF, err := os.Create(encryptedFile)
		if err != nil {
			return fmt.Errorf("create encryption staging file: %w", err)
		}

		srcF, err := os.Open(dumpRawFile)
		if err != nil {
			_ = encF.Close()
			return fmt.Errorf("open raw dump for encryption: %w", err)
		}

		encErr := encryption.EncryptStream(destCfg.Encryption.Passphrase, srcF, encF)
		_ = srcF.Close()
		_ = encF.Close()

		if encErr != nil {
			return fmt.Errorf("encryption failed: %w", encErr)
		}

		encFi, err := os.Stat(encryptedFile)
		if err != nil {
			return fmt.Errorf("stat encrypted dump: %w", err)
		}
		uploadFile = encryptedFile
		uploadSize = encFi.Size()
		fmt.Fprintf(logBuf, "[%s] Encrypted dump with AES-256-GCM. Encrypted size: %d bytes\n", time.Now().UTC().Format(time.RFC3339), uploadSize)
	}

	upF, err := os.Open(uploadFile)
	if err != nil {
		return fmt.Errorf("open file for upload: %w", err)
	}
	defer upF.Close()

	fmt.Fprintf(logBuf, "[%s] Uploading to destination %q (%s) at %s...\n", time.Now().UTC().Format(time.RFC3339), destName, destCfg.Type, targetPath)
	return target.Save(ctx, targetPath, upF, uploadSize)
}

// pruneDestination deletes backups matching this destination's own path pattern
// that fall outside its retention policy. Filtering prevents destinations that
// share a directory (e.g. .sql.gz and .sql.gz.enc) from pruning each other.
func (r *Runner) pruneDestination(ctx context.Context, destName string, destCfg config.DestinationConfig, target storage.StorageTarget, dbName, engine, targetPath string, logBuf *bytes.Buffer) {
	if destCfg.Retention == nil {
		return
	}

	pattern, err := destinationPattern(destCfg.Path, dbName, engine)
	if err != nil {
		log.Warn().Err(err).Str("destination", destName).Msg("failed to derive destination pattern for pruning")
		fmt.Fprintf(logBuf, "[%s] WARN: pruning %s skipped, invalid pattern: %v\n", time.Now().UTC().Format(time.RFC3339), destName, err)
		return
	}

	items, err := target.List(ctx, pattern.dir)
	if err != nil {
		log.Warn().Err(err).Str("destination", destName).Msg("failed to list destination backups for pruning")
		fmt.Fprintf(logBuf, "[%s] WARN: pruning %s skipped, list failed: %v\n", time.Now().UTC().Format(time.RFC3339), destName, err)
		return
	}

	var matched []storage.FileItem
	for _, item := range items {
		if pattern.matches(filepath.Base(item.Path)) {
			matched = append(matched, item)
		}
	}

	_, pruneItems := retention.EvaluateRetention(destCfg.Retention, matched, time.Now().UTC())
	for _, item := range pruneItems {
		if item.Path == targetPath {
			continue
		}
		if err := target.Delete(ctx, item.Path); err != nil {
			log.Warn().Err(err).Str("destination", destName).Str("path", item.Path).Msg("failed to prune old backup")
			fmt.Fprintf(logBuf, "[%s] WARN: failed to prune %s: %v\n", time.Now().UTC().Format(time.RFC3339), item.Path, err)
			continue
		}
		fmt.Fprintf(logBuf, "[%s] Pruning old snapshot: %s\n", time.Now().UTC().Format(time.RFC3339), item.Path)
	}
}

func (r *Runner) recordFailure(ctx context.Context, runID, dbName, engine string, size int64, duration time.Duration, dests []string, errMsg, logs string) {
	log.Error().Str("run_id", runID).Str("database", dbName).Str("error", errMsg).Msg("backup run failed")
	if err := r.store.RecordFinish(ctx, runID, "failed", size, duration, dests, errMsg, logs); err != nil {
		log.Error().Err(err).Str("run_id", runID).Str("database", dbName).Msg("failed to record backup failure in store")
	}

	MetricBackupCount.WithLabelValues(dbName, "failure").Inc()
	MetricLastRunSuccess.WithLabelValues(dbName).Set(0)

	notify.DispatchNotifications(ctx, r.cfg.Notifications, notify.EventPayload{
		Event:        "failure",
		DatabaseName: dbName,
		Engine:       engine,
		SizeBytes:    size,
		Duration:     duration,
		Destinations: dests,
		Error:        errMsg,
		Timestamp:    time.Now().UTC(),
	})
}

// TestDatabase verifies connectivity to the configured database.
func (r *Runner) TestDatabase(ctx context.Context, dbName string) error {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return fmt.Errorf("database %q not found in config", dbName)
	}
	driver, err := drivers.GetDriver(dbCfg.Engine)
	if err != nil {
		return err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return driver.Ping(pingCtx, dbCfg)
}

// TestDestination verifies reachability (and writability for filesystem) of a destination.
func (r *Runner) TestDestination(ctx context.Context, destName string) error {
	destCfg, ok := r.cfg.Destinations[destName]
	if !ok {
		return fmt.Errorf("destination %q not found in config", destName)
	}
	target, ok := r.destinations[destName]
	if !ok {
		return fmt.Errorf("target handler %q not found", destName)
	}

	probeDir := filepath.Dir(destCfg.Path)
	if idx := strings.Index(probeDir, "{{"); idx >= 0 {
		probeDir = filepath.Clean(probeDir[:idx])
		if probeDir == "." || probeDir == "" {
			probeDir = "."
		}
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return target.Ping(pingCtx, probeDir)
}

// PruneHistory removes backup_runs records older than HistoryRetentionDays.
func (r *Runner) PruneHistory(ctx context.Context) (int64, error) {
	days := r.cfg.Server.HistoryRetentionDays
	if days <= 0 {
		return 0, nil
	}
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	pruned, err := r.store.PruneRuns(ctx, cutoff)
	if err != nil {
		log.Error().Err(err).Int("days", days).Msg("failed to prune old backup history")
		return 0, err
	}
	if pruned > 0 {
		log.Info().Int64("pruned_count", pruned).Int("retention_days", days).Msg("pruned old backup runs from history")
	}
	return pruned, nil
}
