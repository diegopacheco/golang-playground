package codec

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

func header(magic uint16, version uint8, t Type, size uint32) []byte {
	b := make([]byte, HeaderSize)
	binary.BigEndian.PutUint16(b[0:2], magic)
	b[2] = version
	b[3] = byte(t)
	binary.BigEndian.PutUint32(b[4:8], size)
	return b
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		frame Frame
	}{
		{"empty payload", Frame{Type: TypeNotFound, Payload: []byte{}}},
		{"small payload", Frame{Type: TypeGet, Payload: []byte("user:42")}},
		{"binary payload with zero bytes", Frame{Type: TypeOK, Payload: []byte{0, 1, 0, 255}}},
		{"payload at the size limit", Frame{Type: TypeSet, Payload: bytes.Repeat([]byte{7}, MaxPayload)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := Encode(&buf, tt.frame); err != nil {
				t.Fatal(err)
			}
			if buf.Len() != HeaderSize+len(tt.frame.Payload) {
				t.Fatalf("wire size = %d, want header + payload", buf.Len())
			}
			got, err := Decode(&buf)
			if err != nil {
				t.Fatal(err)
			}
			if got.Type != tt.frame.Type || !bytes.Equal(got.Payload, tt.frame.Payload) {
				t.Fatalf("got %s with %d bytes, want %s with %d bytes", got.Type, len(got.Payload), tt.frame.Type, len(tt.frame.Payload))
			}
		})
	}
}

func TestHeaderLayoutIsBigEndian(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, Frame{Type: TypeGet, Payload: []byte("ab")}); err != nil {
		t.Fatal(err)
	}
	want := []byte{0xB1, 0x7E, 0x01, 0x02, 0x00, 0x00, 0x00, 0x02, 'a', 'b'}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("wire = % x, want % x", buf.Bytes(), want)
	}
}

func TestFramesBackToBackOnOneStream(t *testing.T) {
	var buf bytes.Buffer
	for _, p := range []string{"one", "", "three"} {
		if err := Encode(&buf, Frame{Type: TypeOK, Payload: []byte(p)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"one", "", "three"} {
		f, err := Decode(&buf)
		if err != nil || string(f.Payload) != want {
			t.Fatalf("got %q, %v, want %q", f.Payload, err, want)
		}
	}
	if _, err := Decode(&buf); err != io.EOF {
		t.Fatalf("err = %v, want io.EOF at a clean frame boundary", err)
	}
}

func TestEncodeRejectsOversizedPayload(t *testing.T) {
	var buf bytes.Buffer
	err := Encode(&buf, Frame{Type: TypeSet, Payload: make([]byte, MaxPayload+1)})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("%d bytes written for a rejected frame", buf.Len())
	}
}

func TestDecodeRejectsCorruptFrames(t *testing.T) {
	tests := []struct {
		name string
		wire []byte
		want error
	}{
		{"wrong magic", append(header(0xDEAD, Version, TypeGet, 1), 'k'), ErrBadMagic},
		{"unknown version", append(header(Magic, 9, TypeGet, 1), 'k'), ErrBadVersion},
		{"length over the limit is refused before allocating", header(Magic, Version, TypeSet, 0xFFFFFFFF), ErrTooLarge},
		{"header cut short", header(Magic, Version, TypeGet, 1)[:5], ErrShortRead},
		{"payload cut short", append(header(Magic, Version, TypeGet, 10), "abc"...), ErrShortRead},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Decode(bytes.NewReader(tt.wire))
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	var buf bytes.Buffer
	if err := Encode(&buf, Frame{Type: TypeSet, Payload: []byte("seed")}); err != nil {
		f.Fatal(err)
	}
	f.Add(buf.Bytes())
	f.Add(header(0xDEAD, Version, TypeGet, 0))
	f.Add(header(Magic, Version, TypeSet, 0xFFFFFFFF))
	f.Fuzz(func(t *testing.T, wire []byte) {
		frame, err := Decode(bytes.NewReader(wire))
		if err != nil {
			return
		}
		var out bytes.Buffer
		if err := Encode(&out, frame); err != nil {
			t.Fatalf("a decoded frame must encode again: %v", err)
		}
		if !bytes.Equal(out.Bytes(), wire[:out.Len()]) {
			t.Fatalf("re-encoded % x, input started with % x", out.Bytes(), wire[:out.Len()])
		}
	})
}
