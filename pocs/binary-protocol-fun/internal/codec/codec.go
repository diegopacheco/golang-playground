package codec

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	Magic      uint16 = 0xB17E
	Version    uint8  = 1
	HeaderSize        = 8
	MaxPayload        = 1 << 20
)

type Type uint8

const (
	TypeSet      Type = 0x01
	TypeGet      Type = 0x02
	TypeDel      Type = 0x03
	TypeOK       Type = 0x81
	TypeNotFound Type = 0x82
	TypeError    Type = 0x83
)

func (t Type) String() string {
	switch t {
	case TypeSet:
		return "SET"
	case TypeGet:
		return "GET"
	case TypeDel:
		return "DEL"
	case TypeOK:
		return "OK"
	case TypeNotFound:
		return "NOT_FOUND"
	case TypeError:
		return "ERROR"
	}
	return fmt.Sprintf("Type(0x%02x)", uint8(t))
}

var (
	ErrBadMagic   = errors.New("bad magic")
	ErrBadVersion = errors.New("unsupported version")
	ErrTooLarge   = errors.New("frame too large")
	ErrShortRead  = errors.New("short read")
)

type Frame struct {
	Type    Type
	Payload []byte
}

func Encode(w io.Writer, f Frame) error {
	if len(f.Payload) > MaxPayload {
		return fmt.Errorf("encode %s: %d bytes: %w", f.Type, len(f.Payload), ErrTooLarge)
	}
	buf := make([]byte, HeaderSize, HeaderSize+len(f.Payload))
	binary.BigEndian.PutUint16(buf[0:2], Magic)
	buf[2] = Version
	buf[3] = byte(f.Type)
	binary.BigEndian.PutUint32(buf[4:8], uint32(len(f.Payload)))
	buf = append(buf, f.Payload...)
	if _, err := w.Write(buf); err != nil {
		return fmt.Errorf("write %s frame: %w", f.Type, err)
	}
	return nil
}

func Decode(r io.Reader) (Frame, error) {
	var header [HeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return Frame{}, io.EOF
		}
		return Frame{}, fmt.Errorf("%w: header: %w", ErrShortRead, err)
	}
	if magic := binary.BigEndian.Uint16(header[0:2]); magic != Magic {
		return Frame{}, fmt.Errorf("%w: 0x%04x", ErrBadMagic, magic)
	}
	if header[2] != Version {
		return Frame{}, fmt.Errorf("%w: %d", ErrBadVersion, header[2])
	}
	size := binary.BigEndian.Uint32(header[4:8])
	if size > MaxPayload {
		return Frame{}, fmt.Errorf("decode: %d bytes: %w", size, ErrTooLarge)
	}
	f := Frame{Type: Type(header[3]), Payload: make([]byte, size)}
	if _, err := io.ReadFull(r, f.Payload); err != nil {
		return Frame{}, fmt.Errorf("%w: payload of %d bytes: %w", ErrShortRead, size, err)
	}
	return f, nil
}
