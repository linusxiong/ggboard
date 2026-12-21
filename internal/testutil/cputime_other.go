//go:build !unix

package testutil

import "testing"

// ReportCPU reports nothing here: see cputime_unix.go.
func ReportCPU(*testing.B) func() { return func() {} }
