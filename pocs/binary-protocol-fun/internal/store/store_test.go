package store

import "testing"

func TestStoreKeepsItsOwnCopyOfValues(t *testing.T) {
	s := New()
	in := []byte("alice")
	s.Set("user", in)
	in[0] = 'X'
	out, ok := s.Get("user")
	if !ok || string(out) != "alice" {
		t.Fatalf("Get = %q, %v: a caller reusing its buffer must not change stored data", out, ok)
	}
	out[0] = 'Y'
	again, _ := s.Get("user")
	if string(again) != "alice" {
		t.Fatalf("Get = %q: changing a returned value must not change stored data", again)
	}
}

func TestDelReportsWhetherTheKeyExisted(t *testing.T) {
	s := New()
	s.Set("k", []byte("v"))
	if !s.Del("k") {
		t.Fatal("Del of an existing key = false")
	}
	if s.Del("k") {
		t.Fatal("Del of a missing key = true")
	}
	if _, ok := s.Get("k"); ok {
		t.Fatal("key still there after Del")
	}
}
