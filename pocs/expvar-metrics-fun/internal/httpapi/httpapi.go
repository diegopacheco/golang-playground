package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"expvar"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/metrics"
	"github.com/diegopacheco/golang-playground/pocs/expvar-metrics-fun/internal/order"
)

const maxBody = 1 << 16

type orderStore interface {
	Create(ctx context.Context, o order.Order) (order.Order, error)
	Get(ctx context.Context, id string) (order.Order, error)
}

type handler struct {
	store  orderStore
	logger *slog.Logger
}

func Router(store orderStore, logger *slog.Logger, m *metrics.Metrics) http.Handler {
	h := &handler{store: store, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", h.create)
	mux.HandleFunc("GET /orders/{id}", h.get)
	mux.Handle("GET /debug/vars", expvar.Handler())
	return logx.Middleware(m.Middleware(mux))
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var in order.Order
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
		h.writeError(r.Context(), w, fmt.Errorf("decode body: %v: %w", err, order.ErrInvalid))
		return
	}
	created, err := h.store.Create(r.Context(), in)
	if err != nil {
		h.writeError(r.Context(), w, err)
		return
	}
	h.logger.InfoContext(r.Context(), "order created", "order_id", created.ID)
	w.Header().Set("Location", "/orders/"+created.ID)
	h.writeJSON(r.Context(), w, http.StatusCreated, created)
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	o, err := h.store.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(r.Context(), w, err)
		return
	}
	h.writeJSON(r.Context(), w, http.StatusOK, o)
}

func (h *handler) writeJSON(ctx context.Context, w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.logger.ErrorContext(ctx, "encode response", "err", err)
	}
}

func (h *handler) writeError(ctx context.Context, w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, order.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, order.ErrInvalid):
		h.logger.InfoContext(ctx, "invalid request", "err", err)
		http.Error(w, "invalid request", http.StatusBadRequest)
	default:
		h.logger.ErrorContext(ctx, "request failed", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
