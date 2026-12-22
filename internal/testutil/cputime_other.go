//go:build !unix

package testutil

import (
	"testing"
	"time"
)

// ProcessCPU returns 0: the CPU time is read on Unix only (cputime_unix.go).
func ProcessCPU() time.Duration { return 0 }

// ReportCPU reports nothing here: see cputime_unix.go.
func ReportCPU(*testing.B) func() { return func() {} }
