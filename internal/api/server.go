package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/blesswinsamuel/arkbase/internal/engine"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Server struct {
	cfg       *config.Config
	store     *db.Store
	runner    *engine.Runner
	scheduler *engine.Scheduler
	startTime time.Time
	version   string
}

func NewServer(cfg *config.Config, store *db.Store, runner *engine.Runner, scheduler *engine.Scheduler, version string) *Server {
	return &Server{
		cfg:       cfg,
		store:     store,
		runner:    runner,
		scheduler: scheduler,
		startTime: time.Now().UTC(),
		version:   version,
	}
}

func (s *Server) SetupRouter(r chi.Router) huma.API {
	// Skip the short default timeout for streaming downloads and long-running restores,
	// which enforce their own timeouts internally.
	r.Use(requestTimeoutMiddleware(60 * time.Second))

	r.Handle("/metrics", promhttp.Handler())

	// Binary streaming download route (bypasses Huma JSON buffering).
	r.Get("/api/v1/databases/{id}/backups/download", s.handleDownloadBackup)

	humaConfig := huma.DefaultConfig("arkbase API", s.version)
	humaConfig.DocsPath = "/docs"
	humaConfig.DocsRenderer = "scalar"
	humaConfig.OpenAPIPath = "/openapi"

	api := humachi.New(r, humaConfig)

	s.registerSystemRoutes(api)
	s.registerDatabaseRoutes(api)
	s.registerDestinationRoutes(api)
	s.registerHistoryRoutes(api)

	return api
}

func requestTimeoutMiddleware(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/restore") || strings.HasSuffix(r.URL.Path, "/backups/download") {
				next.ServeHTTP(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
