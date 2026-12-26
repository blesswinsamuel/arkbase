package drivers

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/blesswinsamuel/arkbase/internal/config"
)

type PostgresDriver struct{}

func (p *PostgresDriver) Engine() string {
	return "postgres"
}

func buildConnArgsAndEnv(dbCfg config.DatabaseConfig) ([]string, []string) {
	var args []string
	if dbCfg.URI != "" {
		args = append(args, "--dbname", dbCfg.URI)
	} else {
		if dbCfg.Host != "" {
			args = append(args, "-h", dbCfg.Host)
		}
		if dbCfg.Port != 0 {
			args = append(args, "-p", strconv.Itoa(dbCfg.Port))
		}
		if dbCfg.Username != "" {
			args = append(args, "-U", dbCfg.Username)
		}
		if dbCfg.Database != "" {
			args = append(args, "-d", dbCfg.Database)
		}
	}

	env := os.Environ()
	if dbCfg.Password != "" {
		env = append(env, "PGPASSWORD="+dbCfg.Password)
	}
	if dbCfg.SSLMode != "" {
		env = append(env, "PGSSLMODE="+dbCfg.SSLMode)
	}
	return args, env
}

func (p *PostgresDriver) Ping(ctx context.Context, dbCfg config.DatabaseConfig) error {
	var args []string
	if dbCfg.URI != "" {
		args = append(args, "-d", dbCfg.URI)
	} else {
		if dbCfg.Host != "" {
			args = append(args, "-h", dbCfg.Host)
		}
		if dbCfg.Port != 0 {
			args = append(args, "-p", strconv.Itoa(dbCfg.Port))
		}
		if dbCfg.Username != "" {
			args = append(args, "-U", dbCfg.Username)
		}
		if dbCfg.Database != "" {
			args = append(args, "-d", dbCfg.Database)
		}
	}

	_, env := buildConnArgsAndEnv(dbCfg)

	cmd := exec.CommandContext(ctx, "pg_isready", args...)
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg != "" {
			return fmt.Errorf("pg_isready failed: %s", msg)
		}
		return fmt.Errorf("pg_isready failed: %w", err)
	}
	return nil
}

func (p *PostgresDriver) Dump(ctx context.Context, dbCfg config.DatabaseConfig, w io.Writer, logWriter io.Writer) error {
	args, env := buildConnArgsAndEnv(dbCfg)

	// Standard clean flags for logical backups
	args = append(args, "--clean", "--if-exists", "--no-owner", "--no-privileges")
	args = append(args, dbCfg.Options...)

	cmd := exec.CommandContext(ctx, "pg_dump", args...)
	cmd.Env = env

	var stderrBuf bytes.Buffer
	var errWriter io.Writer = &stderrBuf
	if logWriter != nil {
		errWriter = io.MultiWriter(logWriter, &stderrBuf)
	}
	cmd.Stderr = errWriter

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("pg_dump stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("pg_dump start: %w", err)
	}

	gw := gzip.NewWriter(w)
	_, copyErr := io.Copy(gw, stdout)
	closeErr := gw.Close()
	if copyErr != nil {
		_ = stdout.Close()
		_ = cmd.Wait()
		return fmt.Errorf("compress dump stream: %w", copyErr)
	}
	if closeErr != nil {
		_ = cmd.Wait()
		return fmt.Errorf("close gzip writer: %w", closeErr)
	}

	if err := cmd.Wait(); err != nil {
		if stderrBuf.Len() > 0 {
			return fmt.Errorf("pg_dump execution failed: %w: %s", err, strings.TrimSpace(stderrBuf.String()))
		}
		return fmt.Errorf("pg_dump execution failed: %w", err)
	}

	return nil
}

func (p *PostgresDriver) Restore(ctx context.Context, dbCfg config.DatabaseConfig, r io.Reader, logWriter io.Writer) error {
	args, env := buildConnArgsAndEnv(dbCfg)
	// Fail immediately on the first SQL error instead of reporting silent success.
	args = append(args, "-v", "ON_ERROR_STOP=1")

	gr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("open gzip reader: %w", err)
	}
	defer gr.Close()

	cmd := exec.CommandContext(ctx, "psql", args...)
	cmd.Env = env

	var stderrBuf bytes.Buffer
	var errWriter io.Writer = &stderrBuf
	if logWriter != nil {
		errWriter = io.MultiWriter(logWriter, &stderrBuf)
	}

	cmd.Stdin = gr
	cmd.Stdout = logWriter
	cmd.Stderr = errWriter

	if err := cmd.Run(); err != nil {
		if stderrBuf.Len() > 0 {
			return fmt.Errorf("psql restore execution failed: %w: %s", err, strings.TrimSpace(stderrBuf.String()))
		}
		return fmt.Errorf("psql restore execution failed: %w", err)
	}

	return nil
}
