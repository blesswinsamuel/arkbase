package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/rs/zerolog/log"
)

const tsPlaceholder = "__TS__"

// StorageBackupItem represents a physical backup file stored in a destination target.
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

type pathPattern struct {
	dir    string
	prefix string
	suffix string
}

func (p pathPattern) matches(filename string) bool {
	if p.prefix != "" && !strings.HasPrefix(filename, p.prefix) {
		return false
	}
	if p.suffix != "" && !strings.HasSuffix(filename, p.suffix) {
		return false
	}
	return true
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

func destinationPattern(pathTemplate, dbName, engine string) (pathPattern, error) {
	interpolated, err := interpolatePath(pathTemplate, dbName, engine, tsPlaceholder)
	if err != nil {
		return pathPattern{}, err
	}
	p := pathPattern{dir: filepath.Dir(interpolated)}
	baseFilename := filepath.Base(interpolated)
	if strings.Contains(baseFilename, tsPlaceholder) {
		parts := strings.SplitN(baseFilename, tsPlaceholder, 2)
		p.prefix = parts[0]
		p.suffix = parts[1]
	}
	return p, nil
}

func (r *Runner) validateBackupPath(dbName, destName, backupPath string) error {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return fmt.Errorf("database %q not found in config", dbName)
	}
	destCfg, ok := r.cfg.Destinations[destName]
	if !ok {
		return fmt.Errorf("destination %q not found in config", destName)
	}
	pattern, err := destinationPattern(destCfg.Path, dbName, dbCfg.Engine)
	if err != nil {
		return err
	}
	cleanTarget := filepath.Clean(backupPath)
	cleanDir := filepath.Clean(pattern.dir)
	if filepath.Dir(cleanTarget) != cleanDir {
		return fmt.Errorf("backup path %q is outside destination directory", backupPath)
	}
	if !pattern.matches(filepath.Base(cleanTarget)) {
		return fmt.Errorf("backup path %q does not match destination pattern", backupPath)
	}
	return nil
}

// ListDatabaseBackups queries the storage targets configured for a database and returns matching backup files.
func (r *Runner) ListDatabaseBackups(ctx context.Context, dbName, destinationFilter string) ([]StorageBackupItem, error) {
	dbCfg, ok := r.cfg.Databases[dbName]
	if !ok {
		return nil, fmt.Errorf("database %q not found in config", dbName)
	}

	allItems := make([]StorageBackupItem, 0)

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

		pattern, err := destinationPattern(destCfg.Path, dbName, dbCfg.Engine)
		if err != nil {
			log.Warn().Err(err).Str("destination", destName).Msg("failed to interpolate path for backup list")
			continue
		}

		items, err := target.List(ctx, pattern.dir)
		if err != nil {
			log.Warn().Err(err).Str("destination", destName).Msg("failed to list destination files")
			continue
		}

		isEncrypted := destCfg.Encryption != nil && destCfg.Encryption.Enabled

		for _, item := range items {
			fname := filepath.Base(item.Path)
			if !pattern.matches(fname) {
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

	sort.Slice(allItems, func(i, j int) bool {
		return allItems[i].ModTime.After(allItems[j].ModTime)
	})

	return allItems, nil
}

// OpenBackup validates the requested path and opens a read stream for downloading.
func (r *Runner) OpenBackup(ctx context.Context, dbName, destName, backupPath string) (io.ReadCloser, string, error) {
	if err := r.validateBackupPath(dbName, destName, backupPath); err != nil {
		return nil, "", err
	}
	target, ok := r.destinations[destName]
	if !ok {
		return nil, "", fmt.Errorf("target handler %q not found", destName)
	}
	rc, err := target.Open(ctx, backupPath)
	if err != nil {
		return nil, "", err
	}
	return rc, filepath.Base(backupPath), nil
}

// DeleteBackup validates the requested path and removes the backup file from its destination.
func (r *Runner) DeleteBackup(ctx context.Context, dbName, destName, backupPath string) error {
	if err := r.validateBackupPath(dbName, destName, backupPath); err != nil {
		return err
	}
	target, ok := r.destinations[destName]
	if !ok {
		return fmt.Errorf("target handler %q not found", destName)
	}
	return target.Delete(ctx, backupPath)
}
