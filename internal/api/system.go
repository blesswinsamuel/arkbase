package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/blesswinsamuel/arkbase/internal/notify"
	"github.com/danielgtaylor/huma/v2"
)

type StatusOutput struct {
	Body struct {
		Status            string `json:"status" example:"healthy" doc:"Overall system health"`
		Version           string `json:"version" example:"1.0.0" doc:"arkbase version"`
		UptimeSeconds     int64  `json:"uptime_seconds" example:"3600" doc:"Daemon uptime in seconds"`
		DatabaseCount     int    `json:"database_count" example:"5" doc:"Total configured databases"`
		DestinationCount  int    `json:"destination_count" example:"2" doc:"Total configured storage destinations"`
		NotificationCount int    `json:"notification_count" example:"1" doc:"Total configured notification channels"`
	}
}

type StatsOutput struct {
	Body *db.SummaryStats
}

type NotificationInfo struct {
	Name     string   `json:"name" example:"devops_discord"`
	Type     string   `json:"type" example:"discord"`
	OnEvents []string `json:"on_events" example:"[\"failure\"]"`
}

type NotificationsOutput struct {
	Body []NotificationInfo
}

type NotificationNameInput struct {
	Name string `path:"name" doc:"Name of the notification channel"`
}

func notificationName(n config.NotificationConfig, idx int) string {
	if n.Name != "" {
		return n.Name
	}
	return fmt.Sprintf("%s-%d", n.Type, idx+1)
}

func (s *Server) registerSystemRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-status",
		Method:      http.MethodGet,
		Path:        "/api/v1/status",
		Summary:     "Get daemon status",
		Tags:        []string{"System"},
	}, func(_ context.Context, _ *struct{}) (*StatusOutput, error) {
		resp := &StatusOutput{}
		resp.Body.Status = "healthy"
		resp.Body.Version = s.version
		resp.Body.UptimeSeconds = int64(time.Since(s.startTime).Seconds())
		resp.Body.DatabaseCount = len(s.cfg.Databases)
		resp.Body.DestinationCount = len(s.cfg.Destinations)
		resp.Body.NotificationCount = len(s.cfg.Notifications)
		return resp, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/api/v1/stats",
		Summary:     "Get overall backup statistics",
		Tags:        []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*StatsOutput, error) {
		stats, err := s.store.GetSummaryStats(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to get stats", err)
		}
		return &StatsOutput{Body: stats}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-notifications",
		Method:      http.MethodGet,
		Path:        "/api/v1/notifications",
		Summary:     "List configured notification channels (redacted)",
		Tags:        []string{"Notifications"},
	}, func(_ context.Context, _ *struct{}) (*NotificationsOutput, error) {
		list := make([]NotificationInfo, 0, len(s.cfg.Notifications))
		for i, n := range s.cfg.Notifications {
			events := n.OnEvents
			if len(events) == 0 {
				events = []string{"success", "failure"}
			}
			list = append(list, NotificationInfo{
				Name:     notificationName(n, i),
				Type:     n.Type,
				OnEvents: events,
			})
		}
		return &NotificationsOutput{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-notification",
		Method:      http.MethodPost,
		Path:        "/api/v1/notifications/{name}/test",
		Summary:     "Send a test notification to a configured channel",
		Tags:        []string{"Notifications"},
	}, func(ctx context.Context, input *NotificationNameInput) (*TestResultOutput, error) {
		var matched *config.NotificationConfig
		for i := range s.cfg.Notifications {
			if notificationName(s.cfg.Notifications[i], i) == input.Name {
				matched = &s.cfg.Notifications[i]
				break
			}
		}
		if matched == nil {
			return nil, huma.Error404NotFound(fmt.Sprintf("notification %q not found", input.Name))
		}

		payload := notify.EventPayload{
			Event:        "success",
			DatabaseName: "arkbase_test",
			Engine:       "postgres",
			SizeBytes:    1024 * 1024,
			Duration:     420 * time.Millisecond,
			Destinations: []string{"test"},
			Timestamp:    time.Now().UTC(),
		}

		start := time.Now()
		err := notify.SendOne(ctx, *matched, payload)
		latency := time.Since(start).Milliseconds()

		resp := &TestResultOutput{}
		resp.Body.LatencyMs = latency
		if err != nil {
			resp.Body.OK = false
			resp.Body.Message = err.Error()
			return resp, nil
		}
		resp.Body.OK = true
		resp.Body.Message = fmt.Sprintf("Test notification sent to %s", input.Name)
		return resp, nil
	})
}
