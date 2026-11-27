package engine

import (
	"testing"
	"time"
)

func TestMaxScheduleInterval(t *testing.T) {
	now := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		spec string
		want time.Duration
	}{
		{"0 */12 * * *", 12 * time.Hour},
		{"0 2 * * *", 24 * time.Hour},
		{"*/5 * * * *", 5 * time.Minute},
		// Weekdays are not evenly spaced: the widest gap is Friday to Monday.
		{"0 2 * * 1-5", 72 * time.Hour},
	}

	for _, tc := range tests {
		got, err := maxScheduleInterval(tc.spec, now)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		if got != tc.want {
			t.Fatalf("%q: expected %s, got %s", tc.spec, tc.want, got)
		}
	}

	if _, err := maxScheduleInterval("not a cron", now); err == nil {
		t.Fatal("expected an error for an unparseable schedule")
	}
}
