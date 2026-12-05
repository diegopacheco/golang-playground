package host

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

type Engine string

const (
	Compiler    Engine = "compiler"
	Interpreter Engine = "interpreter"
)

type Module struct {
	runtime   wazero.Runtime
	module    api.Module
	functions map[string]api.Function
}

func Load(ctx context.Context, engine Engine, wasm []byte, logs io.Writer) (*Module, error) {
	cfg := wazero.NewRuntimeConfigCompiler()
	if engine == Interpreter {
		cfg = wazero.NewRuntimeConfigInterpreter()
	}
	r := wazero.NewRuntimeWithConfig(ctx, cfg)
	m, err := instantiate(ctx, r, wasm, logs)
	if err != nil {
		return nil, errors.Join(err, r.Close(ctx))
	}
	return &Module{runtime: r, module: m, functions: map[string]api.Function{}}, nil
}

func instantiate(ctx context.Context, r wazero.Runtime, wasm []byte, logs io.Writer) (api.Module, error) {
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		return nil, fmt.Errorf("wasi: %w", err)
	}
	_, err := r.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, m api.Module, ptr, size uint32) {
			if data, ok := m.Memory().Read(ptr, size); ok {
				fmt.Fprintf(logs, "[guest] %s\n", data)
			}
		}).
		Export("log").
		Instantiate(ctx)
	if err != nil {
		return nil, fmt.Errorf("host module env: %w", err)
	}
	compiled, err := r.CompileModule(ctx, wasm)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}
	m, err := r.InstantiateModule(ctx, compiled, wazero.NewModuleConfig().WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("instantiate: %w", err)
	}
	return m, nil
}

func (m *Module) Add(ctx context.Context, a, b int32) (int32, error) {
	out, err := m.Call(ctx, "add", api.EncodeI32(a), api.EncodeI32(b))
	if err != nil {
		return 0, err
	}
	return api.DecodeI32(out[0]), nil
}

func (m *Module) Greet(ctx context.Context, name string) (greeting string, err error) {
	ptr, err := m.write(ctx, name)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, m.free(ctx, ptr)) }()

	out, err := m.Call(ctx, "greet", uint64(ptr), uint64(len(name)))
	if err != nil {
		return "", err
	}
	resultPtr, resultLen := uint32(out[0]>>32), uint32(out[0])
	defer func() { err = errors.Join(err, m.free(ctx, resultPtr)) }()
	data, ok := m.module.Memory().Read(resultPtr, resultLen)
	if !ok {
		return "", fmt.Errorf("read %d bytes at %d: out of range", resultLen, resultPtr)
	}
	return string(data), nil
}

func (m *Module) write(ctx context.Context, text string) (uint32, error) {
	out, err := m.Call(ctx, "alloc", uint64(len(text)))
	if err != nil {
		return 0, err
	}
	ptr := uint32(out[0])
	if !m.module.Memory().Write(ptr, []byte(text)) {
		return 0, errors.Join(fmt.Errorf("write %d bytes at %d: out of range", len(text), ptr), m.free(ctx, ptr))
	}
	return ptr, nil
}

func (m *Module) free(ctx context.Context, ptr uint32) error {
	_, err := m.Call(ctx, "free", uint64(ptr))
	return err
}

func (m *Module) Close(ctx context.Context) error {
	return m.runtime.Close(ctx)
}

func (m *Module) Call(ctx context.Context, name string, params ...uint64) ([]uint64, error) {
	fn, ok := m.functions[name]
	if !ok {
		fn = m.module.ExportedFunction(name)
		if fn == nil {
			return nil, fmt.Errorf("export %q not found", name)
		}
		m.functions[name] = fn
	}
	out, err := fn.Call(ctx, params...)
	if err != nil {
		return nil, fmt.Errorf("call %s: %w", name, err)
	}
	return out, nil
}
