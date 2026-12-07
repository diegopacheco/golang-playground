package message

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/binary-protocol-fun/internal/codec"
)

func TestRequestsSurviveFraming(t *testing.T) {
	tests := []struct {
		name string
		req  Request
	}{
		{"set keeps key and value apart", Request{Op: codec.TypeSet, Key: "user:1", Value: []byte("alice")}},
		{"set with empty value", Request{Op: codec.TypeSet, Key: "k", Value: []byte{}}},
		{"set with a value that looks like a key length", Request{Op: codec.TypeSet, Key: "k", Value: []byte{0, 5, 'x'}}},
		{"get", Request{Op: codec.TypeGet, Key: "user:1"}},
		{"del", Request{Op: codec.TypeDel, Key: "user:1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := tt.req.Frame()
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(f)
			if err != nil {
				t.Fatal(err)
			}
			if got.Op != tt.req.Op || got.Key != tt.req.Key || !bytes.Equal(got.Value, tt.req.Value) {
				t.Fatalf("got %+v, want %+v", got, tt.req)
			}
		})
	}
}

func TestParseRejectsBrokenPayloads(t *testing.T) {
	tests := []struct {
		name  string
		frame codec.Frame
		want  error
	}{
		{"get without key", codec.Frame{Type: codec.TypeGet}, ErrMalformed},
		{"set without key length", codec.Frame{Type: codec.TypeSet, Payload: []byte{1}}, ErrMalformed},
		{"set key length past the payload", codec.Frame{Type: codec.TypeSet, Payload: []byte{0, 9, 'k'}}, ErrMalformed},
		{"set with empty key", codec.Frame{Type: codec.TypeSet, Payload: []byte{0, 0, 'v'}}, ErrMalformed},
		{"reply type sent as a request", codec.Frame{Type: codec.TypeOK, Payload: []byte("x")}, ErrUnknownOp},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Parse(tt.frame); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSetRefusesKeysThatDoNotFitTheLengthField(t *testing.T) {
	_, err := Request{Op: codec.TypeSet, Key: strings.Repeat("k", 1<<16)}.Frame()
	if !errors.Is(err, ErrKeyTooLong) {
		t.Fatalf("err = %v, want ErrKeyTooLong", err)
	}
}
