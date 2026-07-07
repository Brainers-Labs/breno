package sandbox

import (
	"context"
	"testing"
	"time"
)

// Minimal hand-encoded WASM modules (no toolchain needed).

// addWASM: (module (func (export "add") (param i32 i32) (result i32)
//
//	local.get 0  local.get 1  i32.add))
var addWASM = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00, // magic + version
	0x01, 0x07, 0x01, 0x60, 0x02, 0x7f, 0x7f, 0x01, 0x7f, // type: (i32,i32)->i32
	0x03, 0x02, 0x01, 0x00, // func: type 0
	0x07, 0x07, 0x01, 0x03, 0x61, 0x64, 0x64, 0x00, 0x00, // export "add" func 0
	0x0a, 0x09, 0x01, 0x07, 0x00, 0x20, 0x00, 0x20, 0x01, 0x6a, 0x0b, // code
}

// loopWASM: (module (func (export "run") (loop br 0))) — never returns.
var loopWASM = []byte{
	0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
	0x01, 0x04, 0x01, 0x60, 0x00, 0x00, // type: ()->()
	0x03, 0x02, 0x01, 0x00,
	0x07, 0x07, 0x01, 0x03, 0x72, 0x75, 0x6e, 0x00, 0x00, // export "run"
	0x0a, 0x09, 0x01, 0x07, 0x00, 0x03, 0x40, 0x0c, 0x00, 0x0b, 0x0b, // loop br 0
}

func TestWASM_ExecutesWithNoHostAuthority(t *testing.T) {
	s := NewWASMSandbox(64, 5*time.Second)
	got, err := s.Call(context.Background(), addWASM, "add", 2, 3)
	if err != nil {
		t.Fatalf("add call: %v", err)
	}
	if len(got) != 1 || got[0] != 5 {
		t.Fatalf("expected add(2,3)=5, got %v", got)
	}
}

// TestWASM_InfiniteLoopIsBounded is the H4.4 containment proof: a CPU-bound
// (infinite-loop) plugin is interrupted by the per-call timeout instead of
// hanging the host.
func TestWASM_InfiniteLoopIsBounded(t *testing.T) {
	s := NewWASMSandbox(64, 200*time.Millisecond)
	done := make(chan error, 1)
	go func() {
		_, err := s.Call(context.Background(), loopWASM, "run")
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("infinite-loop plugin returned nil error; it should have been interrupted")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("infinite-loop plugin was not bounded — host would hang")
	}
}

func TestWASM_MissingExportRejected(t *testing.T) {
	s := NewWASMSandbox(64, time.Second)
	if _, err := s.Call(context.Background(), addWASM, "nonexistent"); err == nil {
		t.Fatal("calling a missing export should error")
	}
}

func TestWASM_GarbageModuleRejected(t *testing.T) {
	s := NewWASMSandbox(64, time.Second)
	if _, err := s.Call(context.Background(), []byte("not wasm at all"), "run"); err == nil {
		t.Fatal("instantiating garbage bytes should error")
	}
}
