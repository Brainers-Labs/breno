package sandbox

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ProcessSandbox runs a plugin as a constrained subprocess:
//   - environment is an explicit allowlist (PATH only) — the parent's
//     secrets (JWT_SECRET, DB credentials, API keys) are never inherited
//   - working directory is an isolated per-plugin scratch dir
//   - address-space and CPU rlimits are applied via a POSIX ulimit wrapper
//   - an RSS watchdog kills the process group on memory-limit breach
//
// This is process-level containment, not a security boundary against a
// hostile native binary (no chroot/namespaces/seccomp). Untrusted
// third-party plugins remain disabled until the WASM runtime lands (H4.4).
type ProcessSandbox struct {
	mu        sync.Mutex
	execPath  string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	scanner   *bufio.Scanner
	timeout   time.Duration
	maxMemory int64 // bytes
	maxCPU    time.Duration
	workDir   string
	watchStop chan struct{}
	// readRSS is swappable for tests; defaults to reading `ps -o rss=`.
	readRSS func(pid int) (int64, error)
}

func NewProcessSandbox(execPath string, timeout time.Duration) *ProcessSandbox {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &ProcessSandbox{
		execPath:  execPath,
		timeout:   timeout,
		maxMemory: 128 * 1024 * 1024, // default 128MB
		maxCPU:    60 * time.Second,  // default 60s CPU time
		readRSS:   readRSSPs,
	}
}

// pluginEnv is the complete environment a plugin receives. Nothing from the
// parent process leaks through.
func pluginEnv() []string {
	return []string{
		"PATH=/usr/local/bin:/usr/bin:/bin",
		"BRAINERS_PLUGIN=1",
	}
}

func (ps *ProcessSandbox) Start(ctx context.Context) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	workDir, err := os.MkdirTemp("", "brainers-plugin-*")
	if err != nil {
		return fmt.Errorf("create plugin workdir: %w", err)
	}
	ps.workDir = workDir

	// Apply kernel rlimits in the child via a POSIX shell wrapper:
	// -v caps address space (KB), -t caps CPU seconds. exec replaces the
	// shell so the plugin runs under the limits with no extra process.
	limitKB := ps.maxMemory / 1024
	cpuSec := int64(ps.maxCPU.Seconds())
	wrapper := fmt.Sprintf("ulimit -v %d 2>/dev/null; ulimit -t %d 2>/dev/null; exec \"$0\"", limitKB, cpuSec)
	ps.cmd = exec.CommandContext(ctx, "/bin/sh", "-c", wrapper, ps.execPath) // #nosec G204 -- plugin binary is the sandboxed artifact; args are passed separately
	ps.cmd.Env = pluginEnv()
	ps.cmd.Dir = ps.workDir
	// Own process group so Stop kills the plugin and anything it spawned.
	ps.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdin, err := ps.cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := ps.cmd.StdoutPipe()
	if err != nil {
		return err
	}

	ps.stdin = stdin
	ps.stdout = stdout
	ps.scanner = bufio.NewScanner(stdout)

	if err := ps.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start sandbox process: %w", err)
	}

	ps.watchStop = make(chan struct{})
	go ps.watchMemory(ps.cmd.Process.Pid, ps.watchStop)

	return nil
}

// watchMemory polls the child's RSS and kills the process group on breach.
// This is the portable enforcement layer backing the ulimit wrapper (which
// macOS does not honor for -v).
func (ps *ProcessSandbox) watchMemory(pid int, stop chan struct{}) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			rss, err := ps.readRSS(pid)
			if err != nil {
				return // process gone
			}
			if rss > ps.maxMemory {
				_ = syscall.Kill(-pid, syscall.SIGKILL) // whole group
				return
			}
		}
	}
}

// readRSSPs reads resident set size in bytes via ps (portable across
// Linux and macOS).
func readRSSPs(pid int) (int64, error) {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output() // #nosec G204 -- plugin binary is the sandboxed artifact; args are passed separately
	if err != nil {
		return 0, err
	}
	kb, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, err
	}
	return kb * 1024, nil
}

func (ps *ProcessSandbox) Call(method string, params interface{}) (json.RawMessage, error) {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if ps.stdin == nil || ps.scanner == nil {
		return nil, fmt.Errorf("process sandbox not running")
	}

	req := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
		"id":      time.Now().UnixNano(),
	}

	bytesReq, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	// Write request line to process stdin
	_, err = ps.stdin.Write(bytesReq)
	if err != nil {
		return nil, fmt.Errorf("write request failed: %w", err)
	}
	_, _ = ps.stdin.Write([]byte("\n"))

	// Read response line from process stdout
	if !ps.scanner.Scan() {
		return nil, fmt.Errorf("process closed stdout unexpectedly: %v", ps.scanner.Err())
	}

	var resp struct {
		JSONRPC string          `json:"jsonrpc"`
		Result  json.RawMessage `json:"result,omitempty"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
		ID interface{} `json:"id"`
	}

	if err := json.Unmarshal(ps.scanner.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("failed to parse response json: %w", err)
	}

	if resp.Error != nil {
		return nil, fmt.Errorf("sandbox returned error (%d): %s", resp.Error.Code, resp.Error.Message)
	}

	return resp.Result, nil
}

func (ps *ProcessSandbox) Stop() error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if ps.watchStop != nil {
		close(ps.watchStop)
		ps.watchStop = nil
	}
	if ps.stdin != nil {
		_ = ps.stdin.Close()
	}
	if ps.cmd != nil && ps.cmd.Process != nil {
		// Negative pid targets the whole process group.
		_ = syscall.Kill(-ps.cmd.Process.Pid, syscall.SIGKILL)
	}
	if ps.workDir != "" {
		_ = os.RemoveAll(filepath.Clean(ps.workDir))
		ps.workDir = ""
	}
	return nil
}
