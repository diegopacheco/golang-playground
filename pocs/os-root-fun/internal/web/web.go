package web

import (
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/diegopacheco/golang-playground/pocs/os-root-fun/internal/logx"
)

type opener interface {
	Open(name string) (*os.File, error)
}

type handler struct {
	logger *slog.Logger
}

func Routes(logger *slog.Logger, naive, safe opener) http.Handler {
	h := handler{logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /naive", h.serve(naive))
	mux.HandleFunc("GET /safe", h.serve(safe))
	return logx.Middleware(mux)
}

func (h handler) serve(files opener) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		name := r.URL.Query().Get("file")
		f, err := files.Open(name)
		if err != nil {
			h.writeError(w, r, name, err)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			h.writeError(w, r, name, err)
			return
		}
		if info.IsDir() {
			http.Error(w, "not a file", http.StatusBadRequest)
			return
		}
		h.logger.InfoContext(ctx, "served", "file", name, "bytes", info.Size())
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.Copy(w, f); err != nil {
			h.logger.ErrorContext(ctx, "copy file", "file", name, "err", err)
		}
	}
}

func (h handler) writeError(w http.ResponseWriter, r *http.Request, name string, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		h.logger.WarnContext(r.Context(), "blocked", "file", name, "err", err)
		http.Error(w, "path not allowed", http.StatusForbidden)
	}
}
