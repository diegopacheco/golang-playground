package message

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
)

var (
	ErrMalformed  = errors.New("malformed request")
	ErrKeyTooLong = errors.New("key too long")
	ErrUnknownOp  = errors.New("unknown op")
)

type Request struct {
	Op    codec.Type
	Key   string
	Value []byte
}

func (r Request) Frame() (codec.Frame, error) {
	switch r.Op {
	case codec.TypeGet, codec.TypeDel:
		return codec.Frame{Type: r.Op, Payload: []byte(r.Key)}, nil
	case codec.TypeSet:
		if len(r.Key) > math.MaxUint16 {
			return codec.Frame{}, fmt.Errorf("%w: %d bytes", ErrKeyTooLong, len(r.Key))
		}
		payload := binary.BigEndian.AppendUint16(nil, uint16(len(r.Key)))
		payload = append(payload, r.Key...)
		return codec.Frame{Type: r.Op, Payload: append(payload, r.Value...)}, nil
	}
	return codec.Frame{}, fmt.Errorf("%w: %s", ErrUnknownOp, r.Op)
}

func Parse(f codec.Frame) (Request, error) {
	switch f.Type {
	case codec.TypeGet, codec.TypeDel:
		if len(f.Payload) == 0 {
			return Request{}, fmt.Errorf("%w: %s without key", ErrMalformed, f.Type)
		}
		return Request{Op: f.Type, Key: string(f.Payload)}, nil
	case codec.TypeSet:
		if len(f.Payload) < 2 {
			return Request{}, fmt.Errorf("%w: SET without key length", ErrMalformed)
		}
		n := int(binary.BigEndian.Uint16(f.Payload))
		if n == 0 || len(f.Payload) < 2+n {
			return Request{}, fmt.Errorf("%w: SET key length %d, payload %d", ErrMalformed, n, len(f.Payload))
		}
		return Request{Op: f.Type, Key: string(f.Payload[2 : 2+n]), Value: f.Payload[2+n:]}, nil
	}
	return Request{}, fmt.Errorf("%w: %s", ErrUnknownOp, f.Type)
}
