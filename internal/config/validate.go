package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"text/template"

	"github.com/robfig/cron/v3"
)

// Validate checks configuration invariants and returns all validation errors
// joined together so operators can fix every problem in one pass.
func (c *Config) Validate() error {
	var errs []error

	if c.Server.Port < 0 || c.Server.Port > 65535 {
		errs = append(errs, fmt.Errorf("server.port %d must be between 1 and 65535", c.Server.Port))
	}

	if c.Server.HistoryRetentionDays < 0 {
		errs = append(errs, fmt.Errorf("server.history_retention_days %d cannot be negative", c.Server.HistoryRetentionDays))
	}

	if c.Server.Auth.Enabled {
		if c.Server.Auth.Username == "" {
			errs = append(errs, errors.New("server.auth.username is required when auth is enabled"))
		}
		if c.Server.Auth.Password == "" {
			errs = append(errs, errors.New("server.auth.password is required when auth is enabled"))
		}
	}

	for name, dest := range c.Destinations {
		switch dest.Type {
		case DestinationTypeFilesystem:
			// valid
		case DestinationTypeS3:
			if dest.Bucket == "" {
				errs = append(errs, fmt.Errorf("destination %q: bucket is required for s3 destinations", name))
			}
		default:
			errs = append(errs, fmt.Errorf("destination %q: unsupported type %q (expected filesystem or s3)", name, dest.Type))
		}

		if dest.Path == "" {
			errs = append(errs, fmt.Errorf("destination %q: path template is required", name))
		} else if _, err := template.New("path").Parse(dest.Path); err != nil {
			errs = append(errs, fmt.Errorf("destination %q: invalid path template: %w", name, err))
		}

		if dest.Encryption != nil && dest.Encryption.Enabled && dest.Encryption.Passphrase == "" {
			errs = append(errs, fmt.Errorf("destination %q: encryption.passphrase is required when encryption is enabled", name))
		}
	}

	for name, db := range c.Databases {
		switch db.Engine {
		case "postgres", "postgresql":
			// valid
		default:
			errs = append(errs, fmt.Errorf("database %q: unsupported engine %q", name, db.Engine))
		}

		if db.URI != "" {
			if _, err := url.Parse(db.URI); err != nil {
				errs = append(errs, fmt.Errorf("database %q: invalid uri: %w", name, err))
			}
		} else if db.Database == "" {
			errs = append(errs, fmt.Errorf("database %q: either uri or database is required", name))
		}

		if db.Schedule != "" {
			if _, err := cron.ParseStandard(db.Schedule); err != nil {
				errs = append(errs, fmt.Errorf("database %q: invalid cron schedule %q: %w", name, db.Schedule, err))
			}
		}

		if db.Timeout < 0 {
			errs = append(errs, fmt.Errorf("database %q: timeout cannot be negative", name))
		}

		for _, destName := range db.Destinations {
			if _, ok := c.Destinations[destName]; !ok {
				errs = append(errs, fmt.Errorf("database %q: references unknown destination %q", name, destName))
			}
		}
	}

	validEvents := []string{"success", "failure"}
	for i, n := range c.Notifications {
		label := n.Name
		if label == "" {
			label = fmt.Sprintf("notifications[%d]", i)
		}

		switch n.Type {
		case "webhook", "discord":
			if n.URL == "" && n.WebhookURL == "" {
				errs = append(errs, fmt.Errorf("notification %q: url or webhook_url is required for type %q", label, n.Type))
			}
		case "telegram":
			if n.BotToken == "" || n.ChatID == "" {
				errs = append(errs, fmt.Errorf("notification %q: bot_token and chat_id are required for type \"telegram\"", label))
			}
		default:
			errs = append(errs, fmt.Errorf("notification %q: unsupported type %q (expected webhook, discord, or telegram)", label, n.Type))
		}

		for _, ev := range n.OnEvents {
			if !slices.Contains(validEvents, ev) {
				errs = append(errs, fmt.Errorf("notification %q: invalid event %q (expected %s)", label, ev, strings.Join(validEvents, " or ")))
			}
		}
	}

	return errors.Join(errs...)
}
