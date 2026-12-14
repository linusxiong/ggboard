package update

import (
	"testing"
	"time"
)

// SetTunables shortens the request timeout, body limit and start delay for a test. Call it before the App is built:
// the values are restored in t.Cleanup, which then runs after the App's own cleanup has stopped every check.
func SetTunables(t testing.TB, timeout time.Duration, body int64, delay time.Duration) {
	t.Helper()
	old := [...]any{requestTimeout, maxBody, startDelay}
	requestTimeout, maxBody, startDelay = timeout, body, delay
	t.Cleanup(func() {
		requestTimeout, maxBody, startDelay = old[0].(time.Duration), old[1].(int64), old[2].(time.Duration)
	})
}

// Boot runs the start hook's check scheduling (App.Start would also start every other hook).
func (s *Service) Boot() { s.boot() }

// DefaultClient is the client Of uses.
var DefaultClient = defaultClient
