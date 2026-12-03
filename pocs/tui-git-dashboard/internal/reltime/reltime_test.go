package reltime

import (
	"testing"
	"time"
)

func TestSince(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ago  time.Duration
		want string
	}{
		{"seconds old commits read as just now instead of a noisy 0m", 30 * time.Second, "just now"},
		{"a clock skewed future commit does not show a negative age", -time.Hour, "just now"},
		{"minutes are floored so 59m never rounds up to an hour", 59*time.Minute + 59*time.Second, "59m ago"},
		{"hours", 5 * time.Hour, "5h ago"},
		{"days", 3 * 24 * time.Hour, "3d ago"},
		{"weeks keep two to four week old repos distinguishable", 15 * 24 * time.Hour, "2w ago"},
		{"months", 90 * 24 * time.Hour, "3mo ago"},
		{"years mark abandoned repos", 800 * 24 * time.Hour, "2y ago"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Since(now.Add(-tt.ago), now); got != tt.want {
				t.Fatalf("Since = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSinceZeroTimeMeansNoCommits(t *testing.T) {
	if got := Since(time.Time{}, time.Now()); got != "never" {
		t.Fatalf("Since(zero) = %q, want never", got)
	}
}
