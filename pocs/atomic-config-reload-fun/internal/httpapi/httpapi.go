package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/diegopacheco/golang-playground/pocs/atomic-config-reload-fun/internal/config"
)

type configLoader interface {
	Load() *config.Config
}

type handler struct {
	configs configLoader
	logger  *slog.Logger
}

func Routes(configs configLoader, logger *slog.Logger) http.Handler {
	h := handler{configs: configs, logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /config", h.getConfig)
	return mux
}

func (h handler) getConfig(w http.ResponseWriter, r *http.Request) {
	c := h.configs.Load()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(c); err != nil {
		h.logger.ErrorContext(r.Context(), "encode config", "err", err)
		return
	}
	h.logger.InfoContext(r.Context(), "config served", "version", c.Version)
}
