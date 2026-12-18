package api

import (
	"crypto/tls"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/diegopacheco/golang-playground/pocs/mtls-fun/internal/logx"
)

type Greeting struct {
	CN            string `json:"cn"`
	Message       string `json:"message"`
	TLSVersion    string `json:"tls_version"`
	CorrelationID string `json:"correlation_id"`
}

type handler struct {
	logger *slog.Logger
}

func Routes(logger *slog.Logger) http.Handler {
	h := handler{logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", h.hello)
	return logx.Middleware(mux)
}

func (h handler) hello(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "client certificate required", http.StatusUnauthorized)
		return
	}
	cn := r.TLS.PeerCertificates[0].Subject.CommonName
	ctx := logx.WithUser(r.Context(), cn)
	g := Greeting{
		CN:            cn,
		Message:       "hello " + cn,
		TLSVersion:    tls.VersionName(r.TLS.Version),
		CorrelationID: logx.From(ctx).CorrelationID,
	}
	h.logger.InfoContext(ctx, "hello", "cn", cn, "tls", g.TLSVersion)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(g); err != nil {
		h.logger.ErrorContext(ctx, "encode greeting", "err", err)
	}
}
