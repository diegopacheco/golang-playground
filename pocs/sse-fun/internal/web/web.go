package web

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/hub"
	"github.com/diegopacheco/golang-playground/pocs/sse-fun/internal/logx"
)

//go:embed index.html
var index []byte

const (
	maxMessage   = 1 << 10
	writeTimeout = 10 * time.Second
)

var ErrEmptyMessage = errors.New("message is empty")

type broker interface {
	Subscribe() (<-chan hub.Event, func())
	Publish(kind, data string) hub.Event
	Count() int
}

type handler struct {
	logger *slog.Logger
	hub    broker
}

type publishRequest struct {
	Message string `json:"message"`
}

type publishResponse struct {
	ID int64 `json:"id"`
}

type stats struct {
	Clients int `json:"clients"`
}

func Routes(logger *slog.Logger, b broker) http.Handler {
	h := handler{logger: logger, hub: b}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.index)
	mux.HandleFunc("GET /events", h.events)
	mux.HandleFunc("POST /publish", h.publish)
	mux.HandleFunc("GET /stats", h.stats)
	return logx.Middleware(mux)
}

func Format(w io.Writer, ev hub.Event) error {
	var b strings.Builder
	fmt.Fprintf(&b, "id: %d\nevent: %s\n", ev.ID, ev.Kind)
	for line := range strings.SplitSeq(ev.Data, "\n") {
		fmt.Fprintf(&b, "data: %s\n", line)
	}
	b.WriteString("\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func (h handler) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(index); err != nil {
		h.logger.ErrorContext(r.Context(), "write index", "err", err)
	}
}

func (h handler) events(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rc := http.NewResponseController(w)
	events, unsubscribe := h.hub.Subscribe()
	defer unsubscribe()
	h.logger.InfoContext(ctx, "client connected", "clients", h.hub.Count())

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if err := h.send(rc, func() error { _, err := io.WriteString(w, ": connected\n\n"); return err }); err != nil {
		h.logger.WarnContext(ctx, "stream failed", "err", err)
		return
	}
	for {
		select {
		case <-ctx.Done():
			h.logger.InfoContext(ctx, "client disconnected", "clients", h.hub.Count()-1)
			return
		case ev := <-events:
			if err := h.send(rc, func() error { return Format(w, ev) }); err != nil {
				h.logger.WarnContext(ctx, "stream failed", "err", err)
				return
			}
		}
	}
}

func (h handler) send(rc *http.ResponseController, write func() error) error {
	if err := rc.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return fmt.Errorf("set write deadline: %w", err)
	}
	if err := write(); err != nil {
		return fmt.Errorf("write event: %w", err)
	}
	if err := rc.Flush(); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return nil
}

func (h handler) publish(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req publishRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMessage)).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		http.Error(w, ErrEmptyMessage.Error(), http.StatusBadRequest)
		return
	}
	ev := h.hub.Publish("message", req.Message)
	h.logger.InfoContext(ctx, "published", "id", ev.ID, "clients", h.hub.Count())
	h.writeJSON(w, r, http.StatusAccepted, publishResponse{ID: ev.ID})
}

func (h handler) stats(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, stats{Clients: h.hub.Count()})
}

func (h handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.logger.ErrorContext(r.Context(), "encode response", "err", err)
	}
}
