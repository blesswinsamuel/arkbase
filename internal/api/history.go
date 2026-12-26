package api

import (
	"context"
	"net/http"

	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/danielgtaylor/huma/v2"
)

type HistoryInput struct {
	Limit    int    `query:"limit" default:"20" doc:"Number of records to return"`
	Offset   int    `query:"offset" default:"0" doc:"Offset for pagination"`
	Database string `query:"database" doc:"Filter by database name"`
	Status   string `query:"status" doc:"Filter by run status (success, failed, running)"`
}

type HistoryOutput struct {
	Body struct {
		Runs  []db.Run `json:"runs"`
		Total int      `json:"total"`
	}
}

type RunIDInput struct {
	ID string `path:"id" doc:"Run UUID"`
}

type RunDetailOutput struct {
	Body *db.Run
}

type RunLogsOutput struct {
	Body struct {
		ID   string `json:"id" example:"run-123"`
		Logs string `json:"logs" example:"[2026-09-14T00:00:00Z] Backup started..."`
	}
}

func (s *Server) registerHistoryRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-history",
		Method:      http.MethodGet,
		Path:        "/api/v1/history",
		Summary:     "Get backup run history",
		Tags:        []string{"History"},
	}, func(ctx context.Context, input *HistoryInput) (*HistoryOutput, error) {
		runs, total, err := s.store.GetRecentRuns(ctx, input.Limit, input.Offset, input.Database, input.Status)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to query history", err)
		}
		if runs == nil {
			runs = []db.Run{}
		}
		resp := &HistoryOutput{}
		resp.Body.Runs = runs
		resp.Body.Total = total
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-run-detail",
		Method:      http.MethodGet,
		Path:        "/api/v1/history/{id}",
		Summary:     "Get run execution details and logs",
		Tags:        []string{"History"},
	}, func(ctx context.Context, input *RunIDInput) (*RunDetailOutput, error) {
		run, err := s.store.GetRun(ctx, input.ID)
		if err != nil {
			return nil, huma.Error404NotFound("run not found")
		}
		return &RunDetailOutput{Body: run}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-run-logs",
		Method:      http.MethodGet,
		Path:        "/api/v1/history/{id}/logs",
		Summary:     "Get run execution output logs",
		Tags:        []string{"History"},
	}, func(ctx context.Context, input *RunIDInput) (*RunLogsOutput, error) {
		logs, err := s.store.GetRunLogs(ctx, input.ID)
		if err != nil {
			return nil, huma.Error404NotFound("run logs not found")
		}
		resp := &RunLogsOutput{}
		resp.Body.ID = input.ID
		resp.Body.Logs = logs
		return resp, nil
	})
}
