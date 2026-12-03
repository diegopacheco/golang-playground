package git

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	outputs map[string]string
	errs    map[string]error
	calls   []string
}

func (f *fakeRunner) Run(_ context.Context, _ string, args ...string) (string, error) {
	f.calls = append(f.calls, args[0])
	return f.outputs[args[0]], f.errs[args[0]]
}

func TestParseStatus(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		want    Status
		wantErr error
	}{
		{
			"ahead behind and every changed entry are counted so the dashboard shows real sync state",
			"# branch.oid 1a2b3c4d5e\n# branch.head main\n# branch.upstream origin/main\n# branch.ab +2 -1\n1 .M N... 100644 100644 100644 a b README.md\n? notes.txt\n",
			Status{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1, Dirty: 2, HasCommits: true},
			nil,
		},
		{
			"a branch without upstream has no ahead behind instead of a fake zero sync",
			"# branch.oid 1a2b3c4d5e\n# branch.head feature/x\n",
			Status{Branch: "feature/x", HasCommits: true},
			nil,
		},
		{
			"a fresh repo has no commits so the log call must be skipped",
			"# branch.oid (initial)\n# branch.head main\n? a.txt\n",
			Status{Branch: "main", Dirty: 1},
			nil,
		},
		{
			"detached head shows the short commit so the user knows where they are",
			"# branch.oid 1a2b3c4d5e6f7a8b\n# branch.head (detached)\n",
			Status{Branch: "detached@1a2b3c4", Detached: true, HasCommits: true},
			nil,
		},
		{
			"output without branch headers means git changed format and must not be trusted",
			"? a.txt\n",
			Status{},
			ErrUnexpectedOutput,
		},
		{
			"a malformed ahead behind line is an error rather than a silent zero",
			"# branch.oid abc\n# branch.head main\n# branch.ab two -one\n",
			Status{},
			ErrUnexpectedOutput,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseStatus(tt.out)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseLog(t *testing.T) {
	tests := []struct {
		name        string
		out         string
		wantTime    time.Time
		wantSubject string
		wantErr     error
	}{
		{"the unit separator keeps subjects with spaces and colons intact", "1767323045\x1ffix: handle a:b in paths\n", time.Unix(1767323045, 0), "fix: handle a:b in paths", nil},
		{"a missing separator is rejected instead of guessing", "1767323045 subject\n", time.Time{}, "", ErrUnexpectedOutput},
		{"a non numeric timestamp is rejected so ages are never wrong", "yesterday\x1fsubject\n", time.Time{}, "", ErrUnexpectedOutput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotTime, gotSubject, err := ParseLog(tt.out)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if !gotTime.Equal(tt.wantTime) || gotSubject != tt.wantSubject {
				t.Fatalf("got %v %q, want %v %q", gotTime, gotSubject, tt.wantTime, tt.wantSubject)
			}
		})
	}
}

func TestInspect(t *testing.T) {
	statusErr := errors.New("not a git repository")
	tests := []struct {
		name      string
		runner    *fakeRunner
		wantCalls string
		wantErr   error
		want      Status
	}{
		{
			"status and log are combined into one row",
			&fakeRunner{outputs: map[string]string{"status": "# branch.oid abc\n# branch.head main\n", "log": "100\x1finitial\n"}},
			"status,log", nil,
			Status{Branch: "main", HasCommits: true, Subject: "initial", CommitTime: time.Unix(100, 0)},
		},
		{
			"an empty repo never runs git log which would fail",
			&fakeRunner{outputs: map[string]string{"status": "# branch.oid (initial)\n# branch.head main\n"}},
			"status", nil,
			Status{Branch: "main"},
		},
		{
			"a git failure reaches the caller unchanged so it can match the cause",
			&fakeRunner{errs: map[string]error{"status": statusErr}},
			"status", statusErr,
			Status{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewClient(tt.runner).Inspect(context.Background(), "repo")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			if calls := strings.Join(tt.runner.calls, ","); calls != tt.wantCalls {
				t.Fatalf("calls = %s, want %s", calls, tt.wantCalls)
			}
		})
	}
}
