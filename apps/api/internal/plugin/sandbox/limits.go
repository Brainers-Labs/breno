package sandbox

import (
	"fmt"
	"time"
)

type ResourceLimits struct {
	MaxMemoryBytes int64
	MaxCPUTime     time.Duration
	MaxOpenFiles   int
}

// EnforceLimits configures the sandbox's resource ceilings. It must be
// called before Start: limits are applied at process launch (ulimit
// wrapper + RSS watchdog in process.go) and cannot be tightened on a
// running child.
func (ps *ProcessSandbox) EnforceLimits(limits ResourceLimits) error {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	if ps.cmd != nil {
		return fmt.Errorf("limits must be set before the sandbox starts")
	}
	if limits.MaxMemoryBytes > 0 {
		ps.maxMemory = limits.MaxMemoryBytes
	}
	if limits.MaxCPUTime > 0 {
		ps.maxCPU = limits.MaxCPUTime
	}
	return nil
}
