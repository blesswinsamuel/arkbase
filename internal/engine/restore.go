package engine

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/engine/drivers"
	"github.com/blesswinsamuel/arkbase/internal/engine/encryption"
)

// RestoreBackup restores a backup file from a storage destination into a target database.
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

	if !r.acquireJob(dbName) {
		return fmt.Errorf("database %q has an active backup or restore in progress", dbName)
	}
	defer r.releaseJob(dbName)

	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout(dbCfg.Timeout))
	defer cancel()

	startTime := time.Now().UTC()
	if logWriter != nil {
		fmt.Fprintf(logWriter, "[%s] Starting restore for database %q from destination %q (%s)\n", startTime.Format(time.RFC3339), dbName, destName, backupPath)
	}

	reader, err := target.Open(jobCtx, backupPath)
	if err != nil {
		return fmt.Errorf("open backup file %s: %w", backupPath, err)
	}
	defer reader.Close()

	var stream io.Reader = reader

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

	restoreErr := driver.Restore(jobCtx, dbCfg, stream, logWriter)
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
