package server_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/client"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/server"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/store"
)

type running struct {
	addr   string
	cancel context.CancelFunc
	done   chan error
}

func start(t *testing.T) running {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	srv := server.New(store.New(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return running{addr: ln.Addr().String(), cancel: cancel, done: done}
}

func dial(t *testing.T, addr string) *client.Client {
	t.Helper()
	c, err := client.Dial(t.Context(), addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func timeout(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestSetGetDelOverTCP(t *testing.T) {
	r := start(t)
	c := dial(t, r.addr)
	ctx := timeout(t)
	if err := c.Set(ctx, "user:1", []byte("alice")); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(ctx, "user:1")
	if err != nil || string(got) != "alice" {
		t.Fatalf("Get = %q, %v, want alice", got, err)
	}
	other := dial(t, r.addr)
	if got, err := other.Get(ctx, "user:1"); err != nil || string(got) != "alice" {
		t.Fatalf("second connection Get = %q, %v: the store is shared by all connections", got, err)
	}
	if err := c.Del(ctx, "user:1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(ctx, "user:1"); !errors.Is(err, client.ErrNotFound) {
		t.Fatalf("Get after Del err = %v, want ErrNotFound", err)
	}
	if err := c.Del(ctx, "user:1"); !errors.Is(err, client.ErrNotFound) {
		t.Fatalf("second Del err = %v, want ErrNotFound", err)
	}
}

func TestMalformedRequestGetsAnErrorAndTheConnectionStaysUsable(t *testing.T) {
	r := start(t)
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := codec.Encode(conn, codec.Frame{Type: codec.TypeSet, Payload: []byte{0, 9, 'k'}}); err != nil {
		t.Fatal(err)
	}
	reply, err := codec.Decode(conn)
	if err != nil || reply.Type != codec.TypeError {
		t.Fatalf("reply = %s %q, %v, want ERROR", reply.Type, reply.Payload, err)
	}
	c := client.New(conn)
	if err := c.Set(timeout(t), "k", []byte("v")); err != nil {
		t.Fatalf("connection unusable after a bad payload: %v", err)
	}
}

func TestCorruptFramesCloseTheConnection(t *testing.T) {
	r := start(t)
	tests := []struct {
		name string
		wire []byte
	}{
		{"bad magic", []byte{0xDE, 0xAD, 1, 2, 0, 0, 0, 1, 'k'}},
		{"oversized length", binary.BigEndian.AppendUint32([]byte{0xB1, 0x7E, 1, 1}, codec.MaxPayload+1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn, err := net.Dial("tcp", r.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Write(tt.wire); err != nil {
				t.Fatal(err)
			}
			reply, err := codec.Decode(conn)
			if err != nil || reply.Type != codec.TypeError {
				t.Fatalf("reply = %s, %v, want ERROR before close", reply.Type, err)
			}
			_, err = codec.Decode(conn)
			var netErr net.Error
			if err == nil || (errors.As(err, &netErr) && netErr.Timeout()) {
				t.Fatalf("err = %v, want the server to close because the stream cannot be trusted after a bad header", err)
			}
		})
	}
}

func TestConcurrentClientsDoNotMixReplies(t *testing.T) {
	r := start(t)
	ctx := timeout(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := range 8 {
		wg.Go(func() {
			c, err := client.Dial(ctx, r.addr)
			if err != nil {
				errs <- err
				return
			}
			defer c.Close()
			for j := range 50 {
				key := fmt.Sprintf("c%d:k%d", i, j)
				want := bytes.Repeat([]byte{byte(i)}, j+1)
				if err := c.Set(ctx, key, want); err != nil {
					errs <- err
					return
				}
				got, err := c.Get(ctx, key)
				if err != nil || !bytes.Equal(got, want) {
					errs <- fmt.Errorf("%s = % x, %v", key, got, err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCancelStopsServeAndClosesOpenConnections(t *testing.T) {
	r := start(t)
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := client.New(conn)
	if err := c.Set(timeout(t), "k", []byte("v")); err != nil {
		t.Fatal(err)
	}
	r.cancel()
	select {
	case err := <-r.done:
		r.done <- err
		if err != nil {
			t.Fatalf("Serve = %v, want nil on shutdown", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
	if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := codec.Decode(conn); !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v, want io.EOF on an idle connection after shutdown", err)
	}
}
