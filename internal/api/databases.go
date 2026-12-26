package api

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/blesswinsamuel/arkbase/internal/engine"
	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog/log"
)

type DatabaseInfo struct {
	Name         string     `json:"name" example:"production_pg"`
	Engine       string     `json:"engine" example:"postgres"`
	Host         string     `json:"host" example:"pg-cluster.internal"`
	Port         int        `json:"port" example:"5432"`
	Database     string     `json:"database" example:"app_db"`
	Schedule     string     `json:"schedule" example:"0 */6 * * *"`
	Destinations []string   `json:"destinations" example:"[\"local_storage\", \"offsite_s3\"]"`
	IsRunning    bool       `json:"is_running" example:"false"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty"`
	LastRun      *db.Run    `json:"last_run,omitempty"`
}

type DatabasesOutput struct {
	Body []DatabaseInfo
}

type DatabaseIDInput struct {
	ID string `path:"id" doc:"Name of the database"`
}

type TriggerBackupOutput struct {
	Body struct {
		Message string `json:"message" example:"Backup triggered"`
	}
}

type TestResultOutput struct {
	Body struct {
		OK        bool   `json:"ok" example:"true"`
		Message   string `json:"message" example:"Connection successful"`
		LatencyMs int64  `json:"latency_ms" example:"42"`
	}
}

type ListBackupsInput struct {
	ID          string `path:"id" doc:"Name of the database"`
	Destination string `query:"destination" doc:"Optional filter by storage destination name"`
}

type ListBackupsOutput struct {
	Body struct {
		Backups []engine.StorageBackupItem `json:"backups"`
	}
}

type DeleteBackupInput struct {
	ID          string `path:"id" doc:"Name of the database"`
	Destination string `query:"destination" required:"true" doc:"Name of storage destination"`
	Path        string `query:"path" required:"true" doc:"Path of backup file in destination"`
}

type DeleteBackupOutput struct {
	Body struct {
		Message string `json:"message" example:"Backup deleted"`
	}
}

type RestoreBackupInput struct {
	ID   string `path:"id" doc:"Name of the database to restore"`
	Body struct {
		Destination string `json:"destination" doc:"Name of storage destination"`
		BackupPath  string `json:"backup_path" doc:"Path of backup file in destination"`
	}
}

type RestoreBackupOutput struct {
	Body struct {
		Message    string `json:"message" example:"Database dev_db restored successfully"`
		DurationMs int64  `json:"duration_ms" example:"1250"`
		Logs       string `json:"logs,omitempty"`
	}
}

func (s *Server) registerDatabaseRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-databases",
		Method:      http.MethodGet,
		Path:        "/api/v1/databases",
		Summary:     "List configured databases",
		Tags:        []string{"Databases"},
	}, func(ctx context.Context, _ *struct{}) (*DatabasesOutput, error) {
		list := make([]DatabaseInfo, 0, len(s.cfg.Databases))
		for name, dbCfg := range s.cfg.Databases {
			host, port, database := dbCfg.DisplayTarget()
			info := DatabaseInfo{
				Name:         name,
				Engine:       dbCfg.Engine,
				Host:         host,
				Port:         port,
				Database:     database,
				Schedule:     dbCfg.Schedule,
				Destinations: dbCfg.Destinations,
				IsRunning:    s.runner.IsRunning(name),
				NextRunAt:    s.scheduler.NextRun(name),
			}

			runs, _, err := s.store.GetRecentRuns(ctx, 1, 0, name, "")
			if err == nil && len(runs) > 0 {
				info.LastRun = &runs[0]
			}

			list = append(list, info)
		}

		sort.Slice(list, func(i, j int) bool {
			return list[i].Name < list[j].Name
		})

		return &DatabasesOutput{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "trigger-database-backup",
		Method:      http.MethodPost,
		Path:        "/api/v1/databases/{id}/backup",
		Summary:     "Trigger on-demand backup for a database",
		Tags:        []string{"Databases"},
	}, func(_ context.Context, input *DatabaseIDInput) (*TriggerBackupOutput, error) {
		if _, ok := s.cfg.Databases[input.ID]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("database %q not found", input.ID))
		}
		if s.runner.IsRunning(input.ID) {
			return nil, huma.Error409Conflict(fmt.Sprintf("backup for %q is already running", input.ID))
		}

		go func(name string) {
			log.Info().Str("database", name).Msg("manual backup started via API")
			if _, err := s.runner.RunBackup(context.Background(), name); err != nil {
				log.Error().Err(err).Str("database", name).Msg("manual backup failed")
			}
		}(input.ID)

		resp := &TriggerBackupOutput{}
		resp.Body.Message = fmt.Sprintf("Backup started for database %s", input.ID)
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-database-connection",
		Method:      http.MethodPost,
		Path:        "/api/v1/databases/{id}/test",
		Summary:     "Test connectivity to a configured database",
		Tags:        []string{"Databases"},
	}, func(ctx context.Context, input *DatabaseIDInput) (*TestResultOutput, error) {
		if _, ok := s.cfg.Databases[input.ID]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("database %q not found", input.ID))
		}

		start := time.Now()
		err := s.runner.TestDatabase(ctx, input.ID)
		latency := time.Since(start).Milliseconds()

		resp := &TestResultOutput{}
		resp.Body.LatencyMs = latency
		if err != nil {
			resp.Body.OK = false
			resp.Body.Message = err.Error()
			return resp, nil
		}
		resp.Body.OK = true
		resp.Body.Message = fmt.Sprintf("Connected to %s successfully", input.ID)
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-database-backups",
		Method:      http.MethodGet,
		Path:        "/api/v1/databases/{id}/backups",
		Summary:     "List backup files in storage destinations for a database",
		Tags:        []string{"Databases"},
	}, func(ctx context.Context, input *ListBackupsInput) (*ListBackupsOutput, error) {
		if _, ok := s.cfg.Databases[input.ID]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("database %q not found", input.ID))
		}
		items, err := s.runner.ListDatabaseBackups(ctx, input.ID, input.Destination)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to list database backups", err)
		}
		resp := &ListBackupsOutput{}
		resp.Body.Backups = items
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "delete-database-backup",
		Method:      http.MethodDelete,
		Path:        "/api/v1/databases/{id}/backups",
		Summary:     "Delete a backup file from a storage destination",
		Tags:        []string{"Databases"},
	}, func(ctx context.Context, input *DeleteBackupInput) (*DeleteBackupOutput, error) {
		if _, ok := s.cfg.Databases[input.ID]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("database %q not found", input.ID))
		}
		if err := s.runner.DeleteBackup(ctx, input.ID, input.Destination, input.Path); err != nil {
			return nil, huma.Error400BadRequest(fmt.Sprintf("failed to delete backup: %v", err))
		}
		resp := &DeleteBackupOutput{}
		resp.Body.Message = "Backup file deleted"
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "restore-database-backup",
		Method:      http.MethodPost,
		Path:        "/api/v1/databases/{id}/restore",
		Summary:     "Restore a database from a storage destination backup",
		Tags:        []string{"Databases"},
	}, func(ctx context.Context, input *RestoreBackupInput) (*RestoreBackupOutput, error) {
		if _, ok := s.cfg.Databases[input.ID]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("database %q not found", input.ID))
		}
		if input.Body.Destination == "" || input.Body.BackupPath == "" {
			return nil, huma.Error400BadRequest("destination and backup_path are required")
		}

		var logBuf bytes.Buffer
		startTime := time.Now()
		err := s.runner.RestoreBackup(ctx, input.ID, input.Body.Destination, input.Body.BackupPath, &logBuf)
		durationMs := time.Since(startTime).Milliseconds()

		if err != nil {
			return nil, huma.Error500InternalServerError(fmt.Sprintf("restore failed: %v", err), fmt.Errorf("%s", logBuf.String()))
		}

		resp := &RestoreBackupOutput{}
		resp.Body.Message = fmt.Sprintf("Database %s restored successfully", input.ID)
		resp.Body.DurationMs = durationMs
		resp.Body.Logs = logBuf.String()
		return resp, nil
	})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	dbName := chi.URLParam(r, "id")
	destName := r.URL.Query().Get("destination")
	backupPath := r.URL.Query().Get("path")

	if _, ok := s.cfg.Databases[dbName]; !ok {
		http.Error(w, "database not found", http.StatusNotFound)
		return
	}
	if destName == "" || backupPath == "" {
		http.Error(w, "destination and path query parameters are required", http.StatusBadRequest)
		return
	}

	rc, filename, err := s.runner.OpenBackup(r.Context(), dbName, destName, backupPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer rc.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	if _, err := io.Copy(w, rc); err != nil {
		log.Warn().Err(err).Str("database", dbName).Str("file", filename).Msg("backup download stream interrupted")
	}
}
