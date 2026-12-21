//go:build unix

package testutil

import (
	"syscall"
	"testing"
	"time"
)

// ProcessCPU returns the CPU time this process has used, 0 where it is not available.
func ProcessCPU() time.Duration {
	var u syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &u) != nil {
		return 0
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

// ReportCPU adds the metric cpu-ns/op: the CPU time (user and system, every goroutine, garbage collection included)
// one operation took. On a machine that also runs other work it says more than the elapsed time. Call it when the
// timer starts and the returned function when the measured loop is over.
func ReportCPU(b *testing.B) func() {
	start := ProcessCPU()
	return func() { b.ReportMetric(float64(ProcessCPU()-start)/float64(b.N), "cpu-ns/op") }
}
