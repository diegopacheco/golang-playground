package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/logx"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/message"
)

type kv interface {
	Set(key string, value []byte)
	Get(key string) ([]byte, bool)
	Del(key string) bool
}

type Server struct {
	store  kv
	logger *slog.Logger
}

func New(store kv, logger *slog.Logger) *Server {
	return &Server{store: store, logger: logger}
}

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		wg.Go(func() { s.handle(ctx, conn) })
	}
}

func (s *Server) handle(ctx context.Context, conn net.Conn) {
	ctx = logx.Conn(ctx, conn.RemoteAddr().String())
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()
	s.logger.InfoContext(ctx, "connected")
	for {
		frame, err := codec.Decode(conn)
		if err != nil {
			s.closeWith(ctx, conn, err)
			return
		}
		reply := s.apply(ctx, frame)
		if err := codec.Encode(conn, reply); err != nil {
			s.logger.WarnContext(ctx, "write reply", "err", err)
			return
		}
	}
}

func (s *Server) closeWith(ctx context.Context, conn net.Conn, err error) {
	switch {
	case errors.Is(err, io.EOF), ctx.Err() != nil:
		s.logger.InfoContext(ctx, "disconnected")
	case errors.Is(err, codec.ErrBadMagic), errors.Is(err, codec.ErrBadVersion), errors.Is(err, codec.ErrTooLarge):
		s.logger.WarnContext(ctx, "corrupt frame, closing", "err", err)
		if werr := codec.Encode(conn, codec.Frame{Type: codec.TypeError, Payload: []byte(err.Error())}); werr != nil {
			s.logger.WarnContext(ctx, "write error reply", "err", werr)
		}
	default:
		s.logger.WarnContext(ctx, "read failed", "err", err)
	}
}

func (s *Server) apply(ctx context.Context, f codec.Frame) codec.Frame {
	req, err := message.Parse(f)
	if err != nil {
		s.logger.WarnContext(ctx, "bad request", "err", err)
		return codec.Frame{Type: codec.TypeError, Payload: []byte(err.Error())}
	}
	s.logger.InfoContext(ctx, "request", "op", req.Op.String(), "key", req.Key)
	switch req.Op {
	case codec.TypeSet:
		s.store.Set(req.Key, req.Value)
		return codec.Frame{Type: codec.TypeOK}
	case codec.TypeGet:
		if v, ok := s.store.Get(req.Key); ok {
			return codec.Frame{Type: codec.TypeOK, Payload: v}
		}
	case codec.TypeDel:
		if s.store.Del(req.Key) {
			return codec.Frame{Type: codec.TypeOK}
		}
	}
	return codec.Frame{Type: codec.TypeNotFound}
}
