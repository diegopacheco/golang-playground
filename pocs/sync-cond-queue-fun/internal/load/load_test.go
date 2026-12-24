package load

import (
	"errors"
	"sync"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/sync-cond-queue-fun/internal/queue"
)

type lossy struct {
	*queue.Cond
	once sync.Once
}

func (l *lossy) Put(v int) error {
	dropped := false
	l.once.Do(func() { dropped = true })
	if dropped {
		return nil
	}
	return l.Cond.Put(v)
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		q       blockingQueue
		wantErr error
	}{
		{"sync.Cond queue delivers every item", queue.NewCond(8), nil},
		{"channel queue delivers every item", queue.NewChan(8), nil},
		{"a queue that drops one item is caught", &lossy{Cond: queue.NewCond(8)}, ErrLost},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Run(tt.q, 4, 3, 20000)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (res.Taken != 20000 || res.PerSecond() <= 0) {
				t.Fatalf("result = %+v", res)
			}
		})
	}
}
