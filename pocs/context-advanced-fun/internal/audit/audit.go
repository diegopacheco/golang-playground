package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type ctxKey struct{}

type Entry struct {
	RequestID string
	Action    string
	Outcome   string
}

type sink interface {
	Write(ctx context.Context, e Entry) error
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

func Handle(ctx context.Context, s sink, action string, budget time.Duration, work func(context.Context) error) error {
	err := work(ctx)
	outcome := "ok"
	if err != nil {
		outcome = err.Error()
	}
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), budget)
	defer cancel()
	if werr := s.Write(actx, Entry{RequestID: RequestID(ctx), Action: action, Outcome: outcome}); werr != nil {
		return errors.Join(err, fmt.Errorf("audit %s: %w", action, werr))
	}
	return err
}

type Log struct {
	delay   time.Duration
	mu      sync.Mutex
	entries []Entry
}

func NewLog(delay time.Duration) *Log {
	return &Log{delay: delay}
}

func (l *Log) Write(ctx context.Context, e Entry) error {
	select {
	case <-time.After(l.delay):
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	return nil
}

func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry(nil), l.entries...)
}
