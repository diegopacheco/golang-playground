package bufpool

import (
	"bytes"
	"testing"
)

func TestPut(t *testing.T) {
	tests := []struct {
		name    string
		size    int
		kept    bool
		dropped int64
		lenNow  int
	}{
		{"a normal buffer is reset before it goes back so the next user starts empty", 512, true, 0, 0},
		{"an oversized buffer is dropped so one huge record does not pin memory", 8192, false, 1, 8192},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := New(4096)
			b := p.Get()
			b.Write(bytes.Repeat([]byte("x"), tt.size))
			if kept := p.Put(b); kept != tt.kept || p.Dropped() != tt.dropped || b.Len() != tt.lenNow {
				t.Fatalf("Put kept=%v dropped=%d len=%d, want %v %d %d", kept, p.Dropped(), b.Len(), tt.kept, tt.dropped, tt.lenNow)
			}
		})
	}
}

func TestGetNeverReturnsAnOversizedBuffer(t *testing.T) {
	p := New(4096)
	for range 50 {
		b := p.Get()
		b.Grow(1 << 20)
		p.Put(b)
	}
	for range 200 {
		b := p.Get()
		if b.Cap() > 4096 || b.Len() != 0 {
			t.Fatalf("Get returned cap %d len %d, oversized or dirty buffers must never come back", b.Cap(), b.Len())
		}
		p.Put(b)
	}
	if p.Dropped() != 50 {
		t.Fatalf("Dropped = %d, want 50", p.Dropped())
	}
}
