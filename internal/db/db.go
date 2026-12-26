package db

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Store struct {
	db *sql.DB
}

type Run struct {
	ID           string     `json:"id"`
	DatabaseName string     `json:"database_name"`
	Engine       string     `json:"engine"`
	Status       string     `json:"status"` // "running", "success", "failed"
	StartedAt    time.Time  `json:"started_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`
	DurationMs   int64      `json:"duration_ms"`
	SizeBytes    int64      `json:"size_bytes"`
	Destinations []string   `json:"destinations"`
	ErrorMessage string     `json:"error_message,omitempty"`
	Logs         string     `json:"logs,omitempty"`
}

type SummaryStats struct {
	TotalDatabases  int        `json:"total_databases"`
	TotalBackups    int        `json:"total_backups"`
	SuccessfulCount int        `json:"successful_count"`
	FailedCount     int        `json:"failed_count"`
	TotalSizeBytes  int64      `json:"total_size_bytes"`
	LastBackupAt    *time.Time `json:"last_backup_at,omitempty"`
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	dbPath := filepath.Join(dataDir, "arkbase.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	db.SetMaxOpenConns(1) // SQLite is best with 1 writer

	goose.SetBaseFS(embedMigrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("sqlite3"); err != nil {
		return nil, fmt.Errorf("set goose dialect: %w", err)
	}
	if err := goose.UpContext(context.Background(), db, "migrations"); err != nil {
		return nil, fmt.Errorf("run sqlite migrations: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) RecordStart(ctx context.Context, id, dbName, engine string) error {
	query := `INSERT INTO backup_runs (id, database_name, engine, status, started_at) VALUES (?, ?, ?, 'running', ?)`
	_, err := s.db.ExecContext(ctx, query, id, dbName, engine, time.Now().UTC())
	return err
}

func (s *Store) RecordFinish(ctx context.Context, id, status string, sizeBytes int64, duration time.Duration, destinations []string, errorMsg, logs string) error {
	destsJSON, _ := json.Marshal(destinations)
	now := time.Now().UTC()
	query := `
	UPDATE backup_runs 
	SET status = ?, completed_at = ?, duration_ms = ?, size_bytes = ?, destinations = ?, error_message = ?, logs = ?
	WHERE id = ?`
	_, err := s.db.ExecContext(ctx, query, status, now, duration.Milliseconds(), sizeBytes, string(destsJSON), errorMsg, logs, id)
	return err
}

func (s *Store) GetRecentRuns(ctx context.Context, limit, offset int, dbFilter, statusFilter string) ([]Run, int, error) {
	if limit <= 0 {
		limit = 20
	}

	var conditions []string
	var filterArgs []any

	if dbFilter != "" {
		conditions = append(conditions, "database_name = ?")
		filterArgs = append(filterArgs, dbFilter)
	}
	if statusFilter != "" {
		conditions = append(conditions, "status = ?")
		filterArgs = append(filterArgs, statusFilter)
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = " WHERE " + strings.Join(conditions, " AND ")
	}

	countQuery := `SELECT COUNT(*) FROM backup_runs` + whereClause
	query := `SELECT id, database_name, engine, status, started_at, completed_at, duration_ms, size_bytes, destinations, error_message FROM backup_runs` + whereClause + ` ORDER BY started_at DESC LIMIT ? OFFSET ?`

	var total int
	if err := s.db.QueryRowContext(ctx, countQuery, filterArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any{}, filterArgs...), limit, offset)
	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var runs []Run
	for rows.Next() {
		var r Run
		var destsStr string
		var completedAt sql.NullTime

		if err := rows.Scan(&r.ID, &r.DatabaseName, &r.Engine, &r.Status, &r.StartedAt, &completedAt, &r.DurationMs, &r.SizeBytes, &destsStr, &r.ErrorMessage); err != nil {
			return nil, 0, err
		}
		if completedAt.Valid {
			r.CompletedAt = &completedAt.Time
		}
		_ = json.Unmarshal([]byte(destsStr), &r.Destinations)
		runs = append(runs, r)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return runs, total, nil
}

// GetLastRunByStatus returns the most recent run for a database with the given
// status, or nil when no such run exists.
func (s *Store) GetLastRunByStatus(ctx context.Context, dbName, status string) (*Run, error) {
	query := `SELECT id, database_name, engine, status, started_at, completed_at, duration_ms, size_bytes, destinations, error_message FROM backup_runs WHERE database_name = ? AND status = ? ORDER BY started_at DESC LIMIT 1`
	var r Run
	var destsStr string
	var completedAt sql.NullTime
	err := s.db.QueryRowContext(ctx, query, dbName, status).Scan(&r.ID, &r.DatabaseName, &r.Engine, &r.Status, &r.StartedAt, &completedAt, &r.DurationMs, &r.SizeBytes, &destsStr, &r.ErrorMessage)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if completedAt.Valid {
		r.CompletedAt = &completedAt.Time
	}
	_ = json.Unmarshal([]byte(destsStr), &r.Destinations)
	return &r, nil
}

// MarkStaleRunsFailed marks any runs still in 'running' state as failed.
// When dbName is empty, it recovers orphaned rows across all databases
// (including databases removed from config).
func (s *Store) MarkStaleRunsFailed(ctx context.Context, dbName string) (int64, error) {
	query := `SELECT id, started_at FROM backup_runs WHERE status = 'running'`
	var args []any
	if dbName != "" {
		query += ` AND database_name = ?`
		args = append(args, dbName)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("select stale runs: %w", err)
	}

	type staleRun struct {
		id        string
		startedAt time.Time
	}
	var stale []staleRun
	for rows.Next() {
		var r staleRun
		if err := rows.Scan(&r.id, &r.startedAt); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("scan stale run: %w", err)
		}
		stale = append(stale, r)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate stale runs: %w", err)
	}
	_ = rows.Close()

	const orphanedMsg = "orphaned run: never finalized (arkbase restarted or failed to record status)"
	now := time.Now().UTC()
	var marked int64
	for _, run := range stale {
		res, err := s.db.ExecContext(ctx, `
		UPDATE backup_runs
		SET status = 'failed', completed_at = ?, duration_ms = ?, error_message = ?
		WHERE id = ? AND status = 'running'`,
			now, now.Sub(run.startedAt).Milliseconds(), orphanedMsg, run.id)
		if err != nil {
			return marked, fmt.Errorf("mark stale run %s: %w", run.id, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return marked, fmt.Errorf("rows affected for stale run %s: %w", run.id, err)
		}
		marked += affected
	}
	return marked, nil
}

func (s *Store) GetRun(ctx context.Context, id string) (*Run, error) {
	query := `SELECT id, database_name, engine, status, started_at, completed_at, duration_ms, size_bytes, destinations, error_message, logs FROM backup_runs WHERE id = ?`
	var r Run
	var destsStr string
	var completedAt sql.NullTime

	err := s.db.QueryRowContext(ctx, query, id).Scan(&r.ID, &r.DatabaseName, &r.Engine, &r.Status, &r.StartedAt, &completedAt, &r.DurationMs, &r.SizeBytes, &destsStr, &r.ErrorMessage, &r.Logs)
	if err != nil {
		return nil, err
	}
	if completedAt.Valid {
		r.CompletedAt = &completedAt.Time
	}
	_ = json.Unmarshal([]byte(destsStr), &r.Destinations)
	return &r, nil
}

func (s *Store) GetRunLogs(ctx context.Context, id string) (string, error) {
	var logs string
	err := s.db.QueryRowContext(ctx, `SELECT logs FROM backup_runs WHERE id = ?`, id).Scan(&logs)
	if err != nil {
		return "", err
	}
	return logs, nil
}

func (s *Store) PruneRuns(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM backup_runs WHERE started_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) GetSummaryStats(ctx context.Context) (*SummaryStats, error) {
	stats := &SummaryStats{}

	row := s.db.QueryRowContext(ctx, `
		SELECT 
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'success' THEN size_bytes ELSE 0 END), 0),
			MAX(started_at)
		FROM backup_runs
	`)
	var lastBackup sql.NullString
	if err := row.Scan(&stats.TotalBackups, &stats.SuccessfulCount, &stats.FailedCount, &stats.TotalSizeBytes, &lastBackup); err != nil {
		return nil, err
	}
	if lastBackup.Valid && lastBackup.String != "" {
		layouts := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05.999999999 -0700 MST",
			"2006-01-02 15:04:05.999999 -0700 MST",
			"2006-01-02 15:04:05 -0700 MST",
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05-07:00",
			"2006-01-02 15:04:05",
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, lastBackup.String); err == nil {
				stats.LastBackupAt = &t
				break
			}
		}
	}

	rowDBs := s.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT database_name) FROM backup_runs`)
	_ = rowDBs.Scan(&stats.TotalDatabases)

	return stats, nil
}
