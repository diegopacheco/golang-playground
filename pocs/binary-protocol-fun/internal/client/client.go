package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/message"
)

var (
	ErrNotFound = errors.New("not found")
	ErrServer   = errors.New("server error")
)

type Client struct {
	mu   sync.Mutex
	conn net.Conn
}

func Dial(ctx context.Context, addr string) (*Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}
	return New(conn), nil
}

func New(conn net.Conn) *Client {
	return &Client{conn: conn}
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) Set(ctx context.Context, key string, value []byte) error {
	_, err := c.do(ctx, message.Request{Op: codec.TypeSet, Key: key, Value: value})
	return err
}

func (c *Client) Get(ctx context.Context, key string) ([]byte, error) {
	return c.do(ctx, message.Request{Op: codec.TypeGet, Key: key})
}

func (c *Client) Del(ctx context.Context, key string) error {
	_, err := c.do(ctx, message.Request{Op: codec.TypeDel, Key: key})
	return err
}

func (c *Client) do(ctx context.Context, req message.Request) ([]byte, error) {
	frame, err := req.Frame()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	deadline, _ := ctx.Deadline()
	if err := c.conn.SetDeadline(deadline); err != nil {
		return nil, fmt.Errorf("set deadline: %w", err)
	}
	if err := codec.Encode(c.conn, frame); err != nil {
		return nil, fmt.Errorf("%s %s: %w", req.Op, req.Key, err)
	}
	reply, err := codec.Decode(c.conn)
	if err != nil {
		return nil, fmt.Errorf("%s %s: read reply: %w", req.Op, req.Key, err)
	}
	switch reply.Type {
	case codec.TypeOK:
		return reply.Payload, nil
	case codec.TypeNotFound:
		return nil, fmt.Errorf("%s %s: %w", req.Op, req.Key, ErrNotFound)
	case codec.TypeError:
		return nil, fmt.Errorf("%s %s: %w: %s", req.Op, req.Key, ErrServer, reply.Payload)
	}
	return nil, fmt.Errorf("%s %s: unexpected reply %s", req.Op, req.Key, reply.Type)
}
