package logx

import (
	"context"
	"crypto/rand"
	"log/slog"
	"os"
)

type ctxKey struct{}

type Fields struct {
	CorrelationID string
	Path          string
	UserID        string
}

func With(ctx context.Context, f Fields) context.Context {
	return context.WithValue(ctx, ctxKey{}, f)
}

func From(ctx context.Context) Fields {
	f, _ := ctx.Value(ctxKey{}).(Fields)
	return f
}

func Conn(ctx context.Context, remote string) context.Context {
	return With(ctx, Fields{CorrelationID: rand.Text(), Path: remote})
}

type handler struct {
	slog.Handler
	service string
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	f := From(ctx)
	r.AddAttrs(
		slog.String("correlation_id", f.CorrelationID),
		slog.String("path", f.Path),
		slog.String("user_id", f.UserID),
		slog.String("service", h.service),
	)
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{Handler: h.Handler.WithAttrs(attrs), service: h.service}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{Handler: h.Handler.WithGroup(name), service: h.service}
}

func New(service string) *slog.Logger {
	return slog.New(handler{Handler: slog.NewJSONHandler(os.Stdout, nil), service: service})
}
