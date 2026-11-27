package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"text/template"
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

type Runner struct {
	cfg          *config.Config
	store        *db.Store
	destinations map[string]storage.StorageTarget
	runningMu    sync.Mutex
	runningJobs  map[string]bool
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

// RecoverStaleRuns marks runs left in 'running' state (e.g. by a previous process
// restart or a failed status update) as failed, for every configured database.
func (r *Runner) RecoverStaleRuns(ctx context.Context) {
	for dbName := range r.cfg.Databases {
		marked, err := r.store.MarkStaleRunsFailed(ctx, dbName)
		if err != nil {
			log.Error().Err(err).Str("database", dbName).Msg("failed to recover stale backup runs")
			continue
		}
		if marked > 0 {
			log.Warn().Int64("count", marked).Str("database", dbName).Msg("marked stale running backup runs as failed")
		}
	}
}

// InitMetrics publishes the gauges that describe configuration and run history
// at startup. Prometheus state starts empty on every restart, and a missing
// series silences whatever alert depends on it.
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

		runs, _, err := r.store.GetRecentRuns(ctx, 1, 0, dbName)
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

func (r *Runner) RunBackup(ctx context.Context, dbName string) (*db.Run, error) {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return nil, fmt.Errorf("database %q not found in config", dbName)
	}

	r.runningMu.Lock()
	if r.runningJobs[dbName] {
		r.runningMu.Unlock()
		return nil, fmt.Errorf("backup for database %q is already in progress", dbName)
	}
	r.runningJobs[dbName] = true
	r.runningMu.Unlock()

	defer func() {
		r.runningMu.Lock()
		delete(r.runningJobs, dbName)
		r.runningMu.Unlock()
	}()

	runID := uuid.New().String()
	startTime := time.Now().UTC()
	var logBuf bytes.Buffer

	// Any previous run still marked 'running' for this database is orphaned
	// (its RecordFinish either failed or was lost to a restart) - recover it
	// before starting a new run so the history never shows zombie runs.
	if marked, err := r.store.MarkStaleRunsFailed(ctx, dbName); err != nil {
		log.Error().Err(err).Str("database", dbName).Msg("failed to recover stale backup runs")
	} else if marked > 0 {
		log.Warn().Int64("count", marked).Str("database", dbName).Msg("marked stale running backup runs as failed")
	}

	log.Info().Str("run_id", runID).Str("database", dbName).Msg("starting backup run")
	fmt.Fprintf(&logBuf, "[%s] Starting backup for %s (engine: %s)\n", startTime.Format(time.RFC3339), dbName, dbCfg.Engine)

	if err := r.store.RecordStart(ctx, runID, dbName, dbCfg.Engine); err != nil {
		log.Error().Err(err).Msg("failed to record backup start in store")
	}

	driver, err := drivers.GetDriver(dbCfg.Engine)
	if err != nil {
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}

	// Create temp directory for staging the dump
	tempDir := filepath.Join(r.cfg.Server.DataDir, "tmp")
	_ = os.MkdirAll(tempDir, 0755)

	dumpRawFile := filepath.Join(tempDir, fmt.Sprintf("%s-%s.raw", dbName, runID))
	defer os.Remove(dumpRawFile)

	rawF, err := os.Create(dumpRawFile)
	if err != nil {
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}

	// Execute dump
	dumpErr := driver.Dump(ctx, dbCfg, rawF, &logBuf)
	_ = rawF.Close()

	if dumpErr != nil {
		errMsg := fmt.Sprintf("dump error: %v", dumpErr)
		fmt.Fprintf(&logBuf, "[%s] ERROR: %s\n", time.Now().UTC().Format(time.RFC3339), errMsg)
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, errMsg, logBuf.String())
		return nil, dumpErr
	}

	rawFi, err := os.Stat(dumpRawFile)
	if err != nil {
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, 0, time.Since(startTime), nil, err.Error(), logBuf.String())
		return nil, err
	}
	rawSize := rawFi.Size()
	fmt.Fprintf(&logBuf, "[%s] Dump succeeded. Size: %d bytes (%.2f MB)\n", time.Now().UTC().Format(time.RFC3339), rawSize, float64(rawSize)/(1024*1024))

	timestampStr := startTime.Format("20060102-150405")
	successfulDests, failedDests := r.deliverDump(ctx, dbName, dbCfg, runID, timestampStr, dumpRawFile, rawSize, tempDir, &logBuf)

	duration := time.Since(startTime)
	if len(successfulDests) == 0 && len(dbCfg.Destinations) > 0 {
		errMsg := "all destination uploads failed"
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, rawSize, duration, successfulDests, errMsg, logBuf.String())
		return nil, fmt.Errorf("%s", errMsg)
	}

	// A backup is only as good as its worst destination: a run that reached the
	// local disk but not object storage is a failed run, not a success.
	if len(failedDests) > 0 {
		errMsg := fmt.Sprintf("destination uploads failed: %s", strings.Join(failedDests, "; "))
		fmt.Fprintf(&logBuf, "[%s] ERROR: %s\n", time.Now().UTC().Format(time.RFC3339), errMsg)
		r.recordFailure(ctx, runID, dbName, dbCfg.Engine, rawSize, duration, successfulDests, errMsg, logBuf.String())
		return nil, fmt.Errorf("%s", errMsg)
	}

	// Success!
	fmt.Fprintf(&logBuf, "[%s] Backup run finished successfully in %s\n", time.Now().UTC().Format(time.RFC3339), duration.Round(time.Millisecond))
	if err := r.store.RecordFinish(ctx, runID, "success", rawSize, duration, successfulDests, "", logBuf.String()); err != nil {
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

	return r.store.GetRun(ctx, runID)
}

// deliverDump uploads the staged dump to every configured destination and then
// enforces each destination's retention policy. It returns the destinations
// that accepted the upload and one failure line per destination that did not.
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

		// Retention is enforced even when this run's upload failed. A destination
		// that is full or unreachable would otherwise keep every old backup it
		// still holds, and stay full forever.
		r.pruneDestination(ctx, destName, destCfg, target, targetPath, logBuf)
	}
	return succeeded, failures
}

// uploadDump encrypts the dump when the destination requires it and stores it.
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

// pruneDestination deletes the backups the destination's retention policy no
// longer keeps.
func (r *Runner) pruneDestination(ctx context.Context, destName string, destCfg config.DestinationConfig, target storage.StorageTarget, targetPath string, logBuf *bytes.Buffer) {
	if destCfg.Retention == nil {
		return
	}

	items, err := target.List(ctx, filepath.Dir(targetPath))
	if err != nil {
		log.Warn().Err(err).Str("destination", destName).Msg("failed to list destination backups for pruning")
		fmt.Fprintf(logBuf, "[%s] WARN: pruning %s skipped, list failed: %v\n", time.Now().UTC().Format(time.RFC3339), destName, err)
		return
	}

	_, pruneItems := retention.EvaluateRetention(destCfg.Retention, items, time.Now().UTC())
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

func interpolatePath(pathTemplate, dbName, engine, timestamp string) (string, error) {
	tmpl, err := template.New("path").Parse(pathTemplate)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	data := map[string]string{
		"Database":  dbName,
		"Engine":    engine,
		"Timestamp": timestamp,
	}
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// StorageBackupItem represents a physical backup file stored in a destination target
type StorageBackupItem struct {
	Database        string    `json:"database"`
	Destination     string    `json:"destination"`
	DestinationType string    `json:"destination_type"`
	Path            string    `json:"path"`
	Filename        string    `json:"filename"`
	SizeBytes       int64     `json:"size_bytes"`
	ModTime         time.Time `json:"mod_time"`
	Encrypted       bool      `json:"encrypted"`
}

// ListDatabaseBackups queries the storage targets configured for a database and returns matching backup files
func (r *Runner) ListDatabaseBackups(ctx context.Context, dbName, destinationFilter string) ([]StorageBackupItem, error) {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return nil, fmt.Errorf("database %q not found in config", dbName)
	}

	var allItems []StorageBackupItem

	for _, destName := range dbCfg.Destinations {
		if destinationFilter != "" && destName != destinationFilter {
			continue
		}

		destCfg, ok := r.cfg.Destinations[destName]
		if !ok {
			continue
		}

		target, ok := r.destinations[destName]
		if !ok {
			continue
		}

		// Interpolate with placeholder to find the directory and filename pattern
		interpolated, err := interpolatePath(destCfg.Path, dbName, dbCfg.Engine, "__TS__")
		if err != nil {
			log.Warn().Err(err).Str("destination", destName).Msg("failed to interpolate path for backup list")
			continue
		}

		dir := filepath.Dir(interpolated)
		baseFilename := filepath.Base(interpolated)
		var prefixMatch, suffixMatch string
		if strings.Contains(baseFilename, "__TS__") {
			parts := strings.SplitN(baseFilename, "__TS__", 2)
			prefixMatch = parts[0]
			suffixMatch = parts[1]
		}

		items, err := target.List(ctx, dir)
		if err != nil {
			log.Warn().Err(err).Str("destination", destName).Msg("failed to list destination files")
			continue
		}

		isEncrypted := destCfg.Encryption != nil && destCfg.Encryption.Enabled

		for _, item := range items {
			fname := filepath.Base(item.Path)
			if prefixMatch != "" && !strings.HasPrefix(fname, prefixMatch) {
				continue
			}
			if suffixMatch != "" && !strings.HasSuffix(fname, suffixMatch) {
				continue
			}

			allItems = append(allItems, StorageBackupItem{
				Database:        dbName,
				Destination:     destName,
				DestinationType: string(destCfg.Type),
				Path:            item.Path,
				Filename:        fname,
				SizeBytes:       item.Size,
				ModTime:         item.ModTime,
				Encrypted:       isEncrypted,
			})
		}
	}

	// Sort newest first
	sort.Slice(allItems, func(i, j int) bool {
		return allItems[i].ModTime.After(allItems[j].ModTime)
	})

	return allItems, nil
}

// RestoreBackup restores a backup file from a storage destination into a target database
func (r *Runner) RestoreBackup(ctx context.Context, dbName, destName, backupPath string, logWriter io.Writer) error {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return fmt.Errorf("database %q not found", dbName)
	}
	destCfg, ok := r.cfg.Destinations[destName]
	if !ok {
		return fmt.Errorf("destination %q not found", destName)
	}
	target, ok := r.destinations[destName]
	if !ok {
		return fmt.Errorf("target handler %q not found", destName)
	}

	driver, err := drivers.GetDriver(dbCfg.Engine)
	if err != nil {
		return err
	}

	r.runningMu.Lock()
	if r.runningJobs[dbName] {
		r.runningMu.Unlock()
		return fmt.Errorf("database %q has an active backup or restore in progress", dbName)
	}
	r.runningJobs[dbName] = true
	r.runningMu.Unlock()

	defer func() {
		r.runningMu.Lock()
		delete(r.runningJobs, dbName)
		r.runningMu.Unlock()
	}()

	startTime := time.Now().UTC()
	if logWriter != nil {
		fmt.Fprintf(logWriter, "[%s] Starting restore for database %q from destination %q (%s)\n", startTime.Format(time.RFC3339), dbName, destName, backupPath)
	}

	reader, err := target.Open(ctx, backupPath)
	if err != nil {
		return fmt.Errorf("open backup file %s: %w", backupPath, err)
	}
	defer reader.Close()

	var stream io.Reader = reader

	// If encrypted, decrypt on the fly
	if destCfg.Encryption != nil && destCfg.Encryption.Enabled && destCfg.Encryption.Passphrase != "" {
		if logWriter != nil {
			fmt.Fprintf(logWriter, "[%s] Decrypting AES-256-GCM backup stream...\n", time.Now().UTC().Format(time.RFC3339))
		}
		pr, pw := io.Pipe()
		go func() {
			decErr := encryption.DecryptStream(destCfg.Encryption.Passphrase, reader, pw)
			_ = pw.CloseWithError(decErr)
		}()
		stream = pr
	}

	if logWriter != nil {
		fmt.Fprintf(logWriter, "[%s] Applying restore stream using %s driver...\n", time.Now().UTC().Format(time.RFC3339), dbCfg.Engine)
	}

	restoreErr := driver.Restore(ctx, dbCfg, stream, logWriter)
	duration := time.Since(startTime)

	if restoreErr != nil {
		if logWriter != nil {
			fmt.Fprintf(logWriter, "[%s] ERROR: Restore failed after %s: %v\n", time.Now().UTC().Format(time.RFC3339), duration.Round(time.Millisecond), restoreErr)
		}
		return restoreErr
	}

	if logWriter != nil {
		fmt.Fprintf(logWriter, "[%s] Restore completed successfully in %s\n", time.Now().UTC().Format(time.RFC3339), duration.Round(time.Millisecond))
	}
	return nil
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
