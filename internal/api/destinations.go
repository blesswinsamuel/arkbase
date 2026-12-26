package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/danielgtaylor/huma/v2"
)

type DestinationInfo struct {
	Name      string                  `json:"name" example:"offsite_s3"`
	Type      string                  `json:"type" example:"s3"`
	Path      string                  `json:"path" example:"backups/{{ .Database }}.enc"`
	Bucket    string                  `json:"bucket,omitempty" example:"company-backups"`
	Endpoint  string                  `json:"endpoint,omitempty" example:"s3.amazonaws.com"`
	Region    string                  `json:"region,omitempty" example:"us-east-1"`
	Encrypted bool                    `json:"encrypted" example:"true"`
	Retention *config.RetentionPolicy `json:"retention,omitempty"`
}

type DestinationsOutput struct {
	Body []DestinationInfo
}

type DestinationNameInput struct {
	Name string `path:"name" doc:"Name of the storage destination"`
}

func (s *Server) registerDestinationRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-destinations",
		Method:      http.MethodGet,
		Path:        "/api/v1/destinations",
		Summary:     "List configured backup destinations",
		Tags:        []string{"Destinations"},
	}, func(_ context.Context, _ *struct{}) (*DestinationsOutput, error) {
		list := make([]DestinationInfo, 0, len(s.cfg.Destinations))
		for name, dest := range s.cfg.Destinations {
			list = append(list, DestinationInfo{
				Name:      name,
				Type:      string(dest.Type),
				Path:      dest.Path,
				Bucket:    dest.Bucket,
				Endpoint:  dest.Endpoint,
				Region:    dest.Region,
				Encrypted: dest.Encryption != nil && dest.Encryption.Enabled,
				Retention: dest.Retention,
			})
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].Name < list[j].Name
		})
		return &DestinationsOutput{Body: list}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "test-destination",
		Method:      http.MethodPost,
		Path:        "/api/v1/destinations/{name}/test",
		Summary:     "Verify reachability of a storage destination",
		Tags:        []string{"Destinations"},
	}, func(ctx context.Context, input *DestinationNameInput) (*TestResultOutput, error) {
		if _, ok := s.cfg.Destinations[input.Name]; !ok {
			return nil, huma.Error404NotFound(fmt.Sprintf("destination %q not found", input.Name))
		}

		start := time.Now()
		err := s.runner.TestDestination(ctx, input.Name)
		latency := time.Since(start).Milliseconds()

		resp := &TestResultOutput{}
		resp.Body.LatencyMs = latency
		if err != nil {
			resp.Body.OK = false
			resp.Body.Message = err.Error()
			return resp, nil
		}
		resp.Body.OK = true
		resp.Body.Message = fmt.Sprintf("Destination %s is reachable and ready", input.Name)
		return resp, nil
	})
}
