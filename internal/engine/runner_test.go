package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blesswinsamuel/arkbase/internal/config"
	"github.com/blesswinsamuel/arkbase/internal/db"
	"github.com/blesswinsamuel/arkbase/internal/engine/storage"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

type fakeTarget struct {
	items   []storage.FileItem
	saveErr error
	saved   []string
	deleted []string
}

func (f *fakeTarget) Save(_ context.Context, relPath string, r io.Reader, size int64) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return err
	}
	f.saved = append(f.saved, relPath)
	f.items = append(f.items, storage.FileItem{Path: relPath, Size: size, ModTime: time.Now().UTC()})
	return nil
}

func (f *fakeTarget) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeTarget) List(context.Context, string) ([]storage.FileItem, error) {
	return f.items, nil
}

func (f *fakeTarget) Delete(_ context.Context, relPath string) error {
	f.deleted = append(f.deleted, relPath)
	return nil
}

func (f *fakeTarget) Ping(context.Context, string) error {
	return nil
}

func (f *fakeTarget) Type() string { return "fake" }

func newTestRunner(t *testing.T, retention *config.RetentionPolicy, local, s3 storage.StorageTarget) *Runner {
	t.Helper()

	cfg := &config.Config{
		Destinations: map[string]config.DestinationConfig{
			"local": {Type: config.DestinationTypeFilesystem, Path: filepath.Join(t.TempDir(), "{{ .Database }}-{{ .Timestamp }}.sql.gz"), Retention: retention},
			"s3":    {Type: config.DestinationTypeS3, Path: "backups/{{ .Database }}/{{ .Database }}-{{ .Timestamp }}.sql.gz.enc", Retention: retention},
		},
		Databases: map[string]config.DatabaseConfig{
			"db": {Engine: "postgres", Destinations: []string{"local", "s3"}},
		},
	}

	return &Runner{
		cfg:          cfg,
		destinations: map[string]storage.StorageTarget{"local": local, "s3": s3},
	}
}

func TestPruneDoesNotTouchSiblingDestinationFiles(t *testing.T) {
	ctx := context.Background()
	sharedDir := t.TempDir()

	plain := &fakeTarget{
		items: []storage.FileItem{
			{Path: filepath.Join(sharedDir, "db-20261101-010000.sql.gz"), Size: 10, ModTime: time.Now().UTC().Add(-48 * time.Hour)},
			{Path: filepath.Join(sharedDir, "db-20261101-010000.sql.gz.enc"), Size: 10, ModTime: time.Now().UTC().Add(-72 * time.Hour)},
			{Path: filepath.Join(sharedDir, "db-20261102-010000.sql.gz"), Size: 10, ModTime: time.Now().UTC().Add(-24 * time.Hour)},
		},
	}
	enc := &fakeTarget{}

	cfg := &config.Config{
		Destinations: map[string]config.DestinationConfig{
			"plain": {Type: config.DestinationTypeFilesystem, Path: filepath.Join(sharedDir, "{{ .Database }}-{{ .Timestamp }}.sql.gz"), Retention: &config.RetentionPolicy{KeepLast: 1}},
			"enc":   {Type: config.DestinationTypeFilesystem, Path: filepath.Join(sharedDir, "{{ .Database }}-{{ .Timestamp }}.sql.gz.enc"), Retention: &config.RetentionPolicy{KeepLast: 1}},
		},
		Databases: map[string]config.DatabaseConfig{
			"db": {Engine: "postgres", Destinations: []string{"plain"}},
		},
	}

	r := &Runner{
		cfg:          cfg,
		destinations: map[string]storage.StorageTarget{"plain": plain, "enc": enc},
	}

	targetPath := filepath.Join(sharedDir, "db-20261103-010000.sql.gz")
	r.pruneDestination(ctx, "plain", cfg.Destinations["plain"], plain, "db", "postgres", targetPath, &bytes.Buffer{})

	if len(plain.deleted) != 1 || filepath.Base(plain.deleted[0]) != "db-20261101-010000.sql.gz" {
		t.Fatalf("expected only old plain backup to be pruned, got %v", plain.deleted)
	}
}

func stagedDump(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "dump.raw")
	if err := os.WriteFile(path, []byte("dumpdata"), 0o600); err != nil {
		t.Fatalf("write staged dump: %v", err)
	}
	return path
}

func oldBackup(name string) storage.FileItem {
	return storage.FileItem{Path: "backups/db/" + name, Size: 10, ModTime: time.Now().UTC().Add(-30 * 24 * time.Hour)}
}

func TestDeliverDumpUploadsToEveryDestinationAndPrunes(t *testing.T) {
	ctx := context.Background()
	local := &fakeTarget{items: []storage.FileItem{oldBackup("db-20261001-010000.sql.gz")}}
	s3 := &fakeTarget{items: []storage.FileItem{oldBackup("db-20261001-010000.sql.gz.enc")}}
	r := newTestRunner(t, &config.RetentionPolicy{KeepLast: 1}, local, s3)

	succeeded, failures := r.deliverDump(ctx, "db", r.cfg.Databases["db"], "run1", "20261114-020000", stagedDump(t), 8, t.TempDir(), &bytes.Buffer{})

	if len(failures) != 0 {
		t.Fatalf("expected no failures, got %v", failures)
	}
	if strings.Join(succeeded, ",") != "local,s3" {
		t.Fatalf("expected both destinations to succeed, got %v", succeeded)
	}
	for name, target := range map[string]*fakeTarget{"local": local, "s3": s3} {
		if len(target.saved) != 1 {
			t.Fatalf("%s: expected 1 upload, got %v", name, target.saved)
		}
		if len(target.deleted) != 1 {
			t.Fatalf("%s: expected exactly one prune, got %v", name, target.deleted)
		}
		if target.deleted[0] != target.items[0].Path {
			t.Fatalf("%s: expected the old backup pruned, got %v", name, target.deleted)
		}
	}
}

func TestDeliverDumpPrunesEvenWhenUploadFails(t *testing.T) {
	ctx := context.Background()
	local := &fakeTarget{}
	s3 := &fakeTarget{
		items: []storage.FileItem{
			oldBackup("db-20261001-010000.sql.gz.enc"),
			{Path: "backups/db/db-20261020-010000.sql.gz.enc", Size: 10, ModTime: time.Now().UTC().Add(-20 * 24 * time.Hour)},
		},
		saveErr: errors.New("storage cap exceeded"),
	}
	r := newTestRunner(t, &config.RetentionPolicy{KeepLast: 1}, local, s3)

	succeeded, failures := r.deliverDump(ctx, "db", r.cfg.Databases["db"], "run1", "20261114-020000", stagedDump(t), 8, t.TempDir(), &bytes.Buffer{})

	if strings.Join(succeeded, ",") != "local" {
		t.Fatalf("expected only local to succeed, got %v", succeeded)
	}
	if len(failures) != 1 || !strings.Contains(failures[0], "storage cap exceeded") {
		t.Fatalf("expected the s3 failure to be reported, got %v", failures)
	}
	if len(s3.deleted) != 1 || s3.deleted[0] != "backups/db/db-20261001-010000.sql.gz.enc" {
		t.Fatalf("expected the failed destination to still be pruned, got %v", s3.deleted)
	}
}

func TestInitMetricsSeedsGaugesFromHistory(t *testing.T) {
	ctx := context.Background()
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	r := newTestRunner(t, &config.RetentionPolicy{KeepLast: 1}, &fakeTarget{}, &fakeTarget{})
	r.store = store
	dbCfg := r.cfg.Databases["db"]
	dbCfg.Schedule = "0 */12 * * *"
	r.cfg.Databases["db"] = dbCfg

	recordRun := func(id, status string) {
		t.Helper()
		if err := store.RecordStart(ctx, id, "db", "postgres"); err != nil {
			t.Fatalf("record start %s: %v", id, err)
		}
		if err := store.RecordFinish(ctx, id, status, 0, time.Second, nil, "", ""); err != nil {
			t.Fatalf("record finish %s: %v", id, err)
		}
	}

	recordRun("run-failed", "failed")
	r.InitMetrics(ctx)
	if got := gaugeValue(t, MetricLastRunSuccess.WithLabelValues("db")); got != 0 {
		t.Fatalf("expected last_run_success 0 when the latest run failed, got %v", got)
	}

	recordRun("run-success", "success")
	r.InitMetrics(ctx)
	if got := gaugeValue(t, MetricLastRunSuccess.WithLabelValues("db")); got != 1 {
		t.Fatalf("expected last_run_success 1 when the latest run succeeded, got %v", got)
	}
	if got := gaugeValue(t, MetricBackupExpectedInterval.WithLabelValues("db")); got != 12*60*60 {
		t.Fatalf("expected a 12h expected interval from the schedule, got %v", got)
	}

	lastSuccess, err := store.GetLastRunByStatus(ctx, "db", "success")
	if err != nil {
		t.Fatalf("load last successful run: %v", err)
	}
	if lastSuccess == nil {
		t.Fatal("expected a successful run in the store")
	}

	// A later failure must not move the last-success timestamp: that is what
	// keeps the stalled alert measuring from the last actual success.
	recordRun("run-failed-again", "failed")
	r.InitMetrics(ctx)
	if got := gaugeValue(t, MetricLastRunSuccess.WithLabelValues("db")); got != 0 {
		t.Fatalf("expected last_run_success 0 after a later failure, got %v", got)
	}
	if got, want := gaugeValue(t, MetricLastSuccessTimestamp.WithLabelValues("db")), float64(lastSuccess.StartedAt.Unix()); got != want {
		t.Fatalf("expected last_successful_backup_timestamp %v, got %v", want, got)
	}
}

func gaugeValue(t *testing.T, g prometheus.Gauge) float64 {
	t.Helper()
	var m dto.Metric
	if err := g.Write(&m); err != nil {
		t.Fatalf("read gauge: %v", err)
	}
	return m.GetGauge().GetValue()
}
