package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/client"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/message"
)

var errUsage = errors.New("usage: client [-addr host:port] [-hex] set KEY VALUE | get KEY | del KEY")

type result struct {
	req   message.Request
	wire  []byte
	value []byte
}

func main() {
	addr := flag.String("addr", "localhost:9096", "server address")
	showHex := flag.Bool("hex", false, "print the request frame bytes")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := run(ctx, *addr, flag.Args())
	report(os.Stdout, res, *showHex, err)
	if err != nil {
		os.Exit(1)
	}
}

func parse(args []string) (message.Request, error) {
	if len(args) < 2 {
		return message.Request{}, errUsage
	}
	switch op, key := strings.ToLower(args[0]), args[1]; {
	case op == "set" && len(args) == 3:
		return message.Request{Op: codec.TypeSet, Key: key, Value: []byte(args[2])}, nil
	case op == "get" && len(args) == 2:
		return message.Request{Op: codec.TypeGet, Key: key}, nil
	case op == "del" && len(args) == 2:
		return message.Request{Op: codec.TypeDel, Key: key}, nil
	}
	return message.Request{}, errUsage
}

func run(ctx context.Context, addr string, args []string) (result, error) {
	req, err := parse(args)
	if err != nil {
		return result{}, err
	}
	frame, err := req.Frame()
	if err != nil {
		return result{}, err
	}
	var wire bytes.Buffer
	if err := codec.Encode(&wire, frame); err != nil {
		return result{}, err
	}
	res := result{req: req, wire: wire.Bytes()}
	c, err := client.Dial(ctx, addr)
	if err != nil {
		return res, err
	}
	defer c.Close()
	switch req.Op {
	case codec.TypeSet:
		err = c.Set(ctx, req.Key, req.Value)
	case codec.TypeGet:
		res.value, err = c.Get(ctx, req.Key)
	case codec.TypeDel:
		err = c.Del(ctx, req.Key)
	}
	return res, err
}

func report(out io.Writer, res result, showHex bool, err error) {
	if showHex && res.wire != nil {
		fmt.Fprintf(out, "request frame (%d bytes):\n%s", len(res.wire), hex.Dump(res.wire))
	}
	switch {
	case errors.Is(err, client.ErrNotFound):
		fmt.Fprintf(out, "%s %s: NOT_FOUND\n", res.req.Op, res.req.Key)
	case err != nil:
		fmt.Fprintf(out, "error: %v\n", err)
	case res.req.Op == codec.TypeGet:
		fmt.Fprintf(out, "GET %s: %s\n", res.req.Key, res.value)
	default:
		fmt.Fprintf(out, "%s %s: OK\n", res.req.Op, res.req.Key)
	}
}
