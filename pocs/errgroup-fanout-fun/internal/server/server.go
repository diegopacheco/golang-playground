package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

type Config struct {
	FastDelay time.Duration
	SlowDelay time.Duration
	SlowEvery int
	FailID    int
}

func (c Config) delay(id int) time.Duration {
	if id != c.FailID && c.SlowEvery > 0 && id%c.SlowEvery == c.SlowEvery-1 {
		return c.SlowDelay
	}
	return c.FastDelay
}

func Handler(cfg Config) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil {
			http.Error(w, "bad item id", http.StatusBadRequest)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(cfg.delay(id)):
		}
		if id == cfg.FailID {
			http.Error(w, "item failed", http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, "item-%d", id)
	})
	return mux
}

type Server struct {
	URL  string
	srv  *http.Server
	done chan error
}

func Start(h http.Handler) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	s := &Server{
		URL:  "http://" + ln.Addr().String(),
		srv:  &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second},
		done: make(chan error, 1),
	}
	go func() { s.done <- s.srv.Serve(ln) }()
	return s, nil
}

func (s *Server) Close(ctx context.Context) error {
	if err := s.srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-s.done; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
