package sandbox

import (
	"context"
	"fmt"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// WASMSandbox runs untrusted plugin code as WebAssembly (H4.4). Unlike the
// process sandbox (which contains a native subprocess), WASM gives a true
// capability boundary: a module has NO host imports unless explicitly granted,
// cannot touch the filesystem, network, or host memory, is bounded to a memory
// page limit, and is interrupted when its call context is cancelled. This is
// the runtime for third-party/untrusted plugins.
type WASMSandbox struct {
	maxMemoryPages uint32        // 64KiB per page
	callTimeout    time.Duration // wall-clock bound per invocation
}

// NewWASMSandbox returns a sandbox with the given memory ceiling (in 64KiB
// pages) and per-call timeout.
func NewWASMSandbox(maxMemoryPages uint32, callTimeout time.Duration) *WASMSandbox {
	if maxMemoryPages == 0 {
		maxMemoryPages = 256 // 16 MiB
	}
	if callTimeout <= 0 {
		callTimeout = 5 * time.Second
	}
	return &WASMSandbox{maxMemoryPages: maxMemoryPages, callTimeout: callTimeout}
}

// Call instantiates the given WASM module (no host imports) and invokes an
// exported function with the provided i32/i64 params, returning its results.
// The module is closed afterward. A CPU-bound or infinite-loop plugin is
// interrupted by the per-call timeout.
func (s *WASMSandbox) Call(ctx context.Context, wasm []byte, fn string, params ...uint64) ([]uint64, error) {
	// Memory-capped runtime; CloseOnContextDone lets a cancelled context
	// unwind a running (even infinitely-looping) guest.
	cfg := wazero.NewRuntimeConfig().
		WithMemoryLimitPages(s.maxMemoryPages).
		WithCloseOnContextDone(true)

	r := wazero.NewRuntimeWithConfig(ctx, cfg)
	defer r.Close(ctx)

	// Deliberately DO NOT instantiate WASI or any host module: the guest has
	// zero ambient authority.
	mod, err := r.Instantiate(ctx, wasm)
	if err != nil {
		return nil, fmt.Errorf("wasm: instantiate: %w", err)
	}

	f := mod.ExportedFunction(fn)
	if f == nil {
		return nil, fmt.Errorf("wasm: no exported function %q", fn)
	}

	callCtx, cancel := context.WithTimeout(ctx, s.callTimeout)
	defer cancel()

	results, err := f.Call(callCtx, params...)
	if err != nil {
		return nil, fmt.Errorf("wasm: call %q: %w", fn, err)
	}
	return results, nil
}

// assert the wazero function type is what we expect (compile-time doc).
var _ = api.Function(nil)
