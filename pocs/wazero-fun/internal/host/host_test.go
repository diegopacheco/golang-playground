package host

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/wazero-fun/internal/guest"
)

func load(t *testing.T, engine Engine, logs *bytes.Buffer) *Module {
	t.Helper()
	m, err := Load(context.Background(), engine, guest.Wasm, logs)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { m.Close(context.Background()) })
	return m
}

func TestEnginesAgree(t *testing.T) {
	tests := []struct {
		name   string
		engine Engine
	}{
		{"compiler runs the guest so the fast path is correct, not only fast", Compiler},
		{"interpreter runs the same guest so platforms without the compiler behave the same", Interpreter},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			m := load(t, tt.engine, &logs)
			sum, err := m.Add(context.Background(), -7, 49)
			if err != nil {
				t.Fatal(err)
			}
			if sum != 42 {
				t.Fatalf("add = %d, want 42", sum)
			}
			got, err := m.Greet(context.Background(), "ana")
			if err != nil {
				t.Fatal(err)
			}
			if got != "hello ANA from go wasm" {
				t.Fatalf("greet = %q", got)
			}
		})
	}
}

func TestGreetPassesStringsThroughLinearMemory(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"multi byte utf8 survives the copy so lengths are bytes, not runes", "joão", "hello JOÃO from go wasm"},
		{"empty name still works so alloc(0) never returns a dangling pointer", "", "hello  from go wasm"},
		{"a long name crosses many bytes so the host reads the length the guest returned", strings.Repeat("a", 5000), "hello " + strings.Repeat("A", 5000) + " from go wasm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			m := load(t, Interpreter, &logs)
			got, err := m.Greet(context.Background(), tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("greet = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHostFunctionReceivesGuestLog(t *testing.T) {
	var logs bytes.Buffer
	m := load(t, Interpreter, &logs)
	if _, err := m.Greet(context.Background(), "bob"); err != nil {
		t.Fatal(err)
	}
	if got := logs.String(); got != "[guest] greet called with bob\n" {
		t.Fatalf("logs = %q, want the guest to call env.log with its own memory", got)
	}
}

func TestCallUnknownExportFails(t *testing.T) {
	var logs bytes.Buffer
	m := load(t, Interpreter, &logs)
	if _, err := m.Call(context.Background(), "missing"); err == nil {
		t.Fatal("want error so a typo in an export name is not a silent no-op")
	}
}

func TestLoadRejectsInvalidModule(t *testing.T) {
	if _, err := Load(context.Background(), Interpreter, []byte("not wasm"), &bytes.Buffer{}); err == nil {
		t.Fatal("want compile error for bytes that are not wasm")
	}
}
