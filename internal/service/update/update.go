// Package update tells administrators when a newer stable ggboard release is out (docs/API.md "Panel updates"). It
// asks GitHub for the latest release once a day (job update_check) and once shortly after start when the last check
// is stale, keeps the answer in the hidden JSON setting update_state, and announces each newer version once with the
// notification event panel_update. Nothing is fetched while the setting update_check is off.
//
// The request carries no version and nothing about the site: GitHub sees an anonymous "ggboard" client asking for
// the public latest release of linusxiong/ggboard, revalidated with If-None-Match.
package update

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/notify"
)

// Settings keys (internal/settings/defs.go).
const (
	KeyEnabled = "update_check" // bool, group site
	KeyState   = "update_state" // hidden JSON: State
)

// JobCheck is the daily check (05:37 server time: away from the hourly jobs and from geoip_update at 05:23).
const (
	JobCheck     = "update_check"
	JobCheckSpec = "37 5 * * *"
)

// Repo is the GitHub repository whose latest release is the newest version; DefaultAPIBase is GitHub's REST API.
const (
	Repo           = "linusxiong/ggboard"
	DefaultAPIBase = "https://api.github.com"
)

// Tunables (variables so tests can shorten them).
var (
	// requestTimeout bounds one request to GitHub (connect, headers and body).
	requestTimeout = 15 * time.Second
	// maxBody caps the release JSON (a release with long notes is a few tens of KB).
	maxBody int64 = 1 << 20
	// startDelay is how long after start the first check waits, so it never competes with startup.
	startDelay = 2 * time.Minute
	// staleAfter: the check after start runs only when the last successful one is older than this.
	staleAfter = 12 * time.Hour
)

// Errors of Check besides a *CheckError.
var (
	ErrDisabled = errors.New("update checks are turned off (update_check)")
	ErrStopped  = errors.New("update: stopped")
)

// CheckError is a check that GitHub did not answer usefully (unreachable, an HTTP error, a body that is not a
// release). Its message is one of a fixed set of English sentences (translated by internal/httpx), never text that
// came from the other side.
type CheckError struct {
	msg string
	err error
}

func (e *CheckError) Error() string { return e.msg }
func (e *CheckError) Unwrap() error { return e.err }

func checkErr(msg string, err error) *CheckError { return &CheckError{msg: msg, err: err} }

var (
	errRateLimited = checkErr("GitHub rate limit reached; try again later", nil)
	errTooLarge    = checkErr("GitHub's answer is larger than 1 MiB", nil)
	errNotRelease  = checkErr("GitHub's answer is not a release", nil)
	errBadTag      = checkErr("the latest release's tag is not a version", nil)
	errPrerelease  = checkErr("the latest release is a draft or a pre-release", nil)
)

// Release is the newest stable release as GitHub described it.
type Release struct {
	Version     string     `json:"version"`      // "1.2.4"
	Tag         string     `json:"tag"`          // "v1.2.4"
	URL         string     `json:"url"`          // the release page
	PublishedAt *time.Time `json:"published_at"` // null when GitHub gave none
	Security    bool       `json:"security"`     // the notes have a "### Security" / "### 安全" heading
}

// State is the stored result (setting update_state). It survives restarts, so a restart neither forgets the latest
// release nor announces it again.
type State struct {
	Latest    *Release   `json:"latest"`
	ETag      string     `json:"etag"`       // of the 200 answer that gave Latest
	CheckedAt *time.Time `json:"checked_at"` // the last check GitHub answered (200, 304 or 404)
	Error     string     `json:"error"`      // why the last check failed; "" after a successful one
	Notified  string     `json:"notified"`   // the last version announced with panel_update
}

// Status is GET /admin/system/update (docs/API.md "Panel updates").
type Status struct {
	Enabled     bool       `json:"enabled"`
	Current     string     `json:"current"`
	CurrentBase *string    `json:"current_base"`
	Latest      *Release   `json:"latest"`
	Available   bool       `json:"available"`
	CheckedAt   *time.Time `json:"checked_at"`
	Error       string     `json:"error"`
}

// Enabled reports the update_check setting.
func Enabled(a *app.App) bool { return a.Settings.Bool(KeyEnabled) }

// Load returns the stored state (the zero State before the first check or when the row is unreadable).
func Load(a *app.App) State {
	var st State
	if err := a.Settings.JSON(KeyState, &st); err != nil {
		return State{}
	}
	return st
}

// StatusOf describes the running version and the stored result.
func StatusOf(a *app.App) Status {
	st := Load(a)
	out := Status{Enabled: Enabled(a), Current: a.Version, Latest: st.Latest, CheckedAt: st.CheckedAt, Error: st.Error}
	if base, ok := BaseVersion(a.Version); ok {
		b := base.String()
		out.CurrentBase = &b
		out.Available = newer(st.Latest, base)
	}
	return out
}

// newer reports whether latest is a higher version than base.
func newer(latest *Release, base Version) bool {
	if latest == nil {
		return false
	}
	lv, ok := ParseSemver(latest.Version)
	return ok && Compare(lv, base) > 0
}

const componentName = "update"

// Service runs the checks of one App. Build it with Of.
type Service struct {
	a   *app.App
	sem chan struct{} // one check at a time (job, start check, POST /admin/system/update/check)

	mu      sync.Mutex // guards the fields below
	base    string
	client  *http.Client
	stopped bool

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Of returns the App's Service, created on first use (nil when the App closed before it was created; a nil or
// stopped Service answers Check with ErrStopped).
func Of(a *app.App) *Service {
	s, _ := a.Component(componentName, func() any { return newService(a) }).(*Service)
	return s
}

func newService(a *app.App) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		a:      a,
		sem:    make(chan struct{}, 1),
		base:   DefaultAPIBase,
		client: defaultClient(),
		ctx:    ctx,
		cancel: cancel,
	}
}

// defaultClient uses the default transport, which honours HTTPS_PROXY / HTTP_PROXY / NO_PROXY.
func defaultClient() *http.Client {
	return &http.Client{Timeout: requestTimeout, CheckRedirect: checkRedirect}
}

func init() {
	app.RegisterJob(JobCheck, JobCheckSpec, func(ctx context.Context, a *app.App) error {
		err := Of(a).Check(ctx)
		if errors.Is(err, ErrDisabled) || errors.Is(err, ErrStopped) {
			return nil
		}
		return err
	})
	app.RegisterStartHook(componentName, func(a *app.App) {
		if s := Of(a); s != nil {
			s.boot()
		}
	})
}

// SetEndpoint points the checker at base (the API root; "" = DefaultAPIBase) using client (nil = the default
// client). Tests use an httptest server.
func (s *Service) SetEndpoint(base string, client *http.Client) {
	if base == "" {
		base = DefaultAPIBase
	}
	if client == nil {
		client = defaultClient()
	}
	s.mu.Lock()
	s.base, s.client = strings.TrimRight(base, "/"), client
	s.mu.Unlock()
}

func (s *Service) endpoint() (string, *http.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.base, s.client
}

// Stop cancels a running check and waits for the start check (app.Stopper).
func (s *Service) Stop(ctx context.Context) error {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.cancel()
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// boot schedules the check after start: startDelay later, when update_check is on and the last successful check is
// older than staleAfter (or there was none). Startup never waits for it.
func (s *Service) boot() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTimer(startDelay)
		defer t.Stop()
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
		}
		if !Enabled(s.a) {
			return
		}
		if st := Load(s.a); st.CheckedAt != nil && time.Since(*st.CheckedAt) < staleAfter {
			return
		}
		if err := s.Check(s.ctx); err != nil && !errors.Is(err, ErrDisabled) && !errors.Is(err, ErrStopped) {
			s.a.Log.Warn("update: check after start failed; the daily job retries", "err", err)
		}
	}()
}

// Check asks GitHub for the latest release now and stores the result: on success the release (or none), checked_at
// and an empty error; on failure the error, keeping the last known release. A newer release than the running one
// that was not announced yet is announced (panel_update). It waits for a check already running. Errors: ErrDisabled
// while update_check is off, ErrStopped after the App closed, a *CheckError when GitHub did not answer usefully, or
// the error of saving the state.
func (s *Service) Check(ctx context.Context) error {
	if s == nil || s.ctx.Err() != nil {
		return ErrStopped
	}
	if !Enabled(s.a) {
		return ErrDisabled
	}
	select {
	case s.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	case <-s.ctx.Done():
		return ErrStopped
	}
	defer func() { <-s.sem }()
	if !Enabled(s.a) { // turned off while waiting
		return ErrDisabled
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)() // Stop cancels the request

	st := Load(s.a)
	res, err := s.fetch(ctx, st)
	if err != nil {
		st.Error = err.Error()
		s.a.Log.Warn("update: check failed, keeping the last known release", "err", err, "latest", releaseVersion(st.Latest))
	} else {
		now := time.Now().UTC()
		st.CheckedAt, st.Error = &now, ""
		if !res.notModified {
			st.Latest, st.ETag = res.latest, res.etag
		}
		s.announce(&st)
		s.a.Log.Info("update: checked", "current", s.a.Version, "latest", releaseVersion(st.Latest), "not_modified", res.notModified)
	}
	if serr := s.a.Settings.SetContext(context.WithoutCancel(ctx), map[string]any{KeyState: st}); serr != nil {
		s.a.Log.Error("update: cannot save "+KeyState, "err", serr)
		if err == nil {
			err = fmt.Errorf("update: save %s: %w", KeyState, serr)
		}
	}
	return err
}

func releaseVersion(r *Release) string {
	if r == nil {
		return ""
	}
	return r.Version
}

// announce emits panel_update once per version: when the latest release is newer than the running one, differs from
// the last announced version and a notification channel is configured (without one nothing could be delivered, so
// the version is announced once one is set up).
func (s *Service) announce(st *State) {
	base, ok := BaseVersion(s.a.Version)
	if !ok || !newer(st.Latest, base) || st.Latest.Version == st.Notified || !notify.Enabled(s.a) {
		return
	}
	notify.Emit(s.a, notify.PanelUpdate(s.a, notify.Update{
		Current: s.a.Version, Latest: st.Latest.Version, Security: st.Latest.Security, URL: st.Latest.URL,
	}))
	st.Notified = st.Latest.Version
}

// result is one answer of GitHub.
type result struct {
	latest      *Release // nil: the repository has no release
	etag        string
	notModified bool // 304: the stored release is still the latest
}

// githubRelease is the part of GitHub's release object we read.
type githubRelease struct {
	TagName     string     `json:"tag_name"`
	HTMLURL     string     `json:"html_url"`
	PublishedAt *time.Time `json:"published_at"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
}

// fetch performs GET /repos/<Repo>/releases/latest, revalidating the stored release with its ETag.
func (s *Service) fetch(ctx context.Context, st State) (result, error) {
	base, client := s.endpoint()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return result{}, err
	}
	req.Header.Set("User-Agent", "ggboard")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if st.Latest != nil && st.ETag != "" {
		req.Header.Set("If-None-Match", st.ETag)
	}
	resp, err := client.Do(req) //nolint:gosec // G107: a fixed GitHub API URL (tests point it at a local server)
	if err != nil {
		return result{}, checkErr("cannot reach GitHub: "+requestFailure(err), err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch code := resp.StatusCode; {
	case code == http.StatusOK:
	case code == http.StatusNotModified && st.Latest != nil:
		return result{notModified: true}, nil
	case code == http.StatusNotFound: // no release yet (/latest answers 404 without one)
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return result{}, nil
	case code == http.StatusTooManyRequests,
		code == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return result{}, errRateLimited
	default:
		return result{}, checkErr(fmt.Sprintf("GitHub answered HTTP %d", code), nil)
	}

	if resp.ContentLength > maxBody {
		return result{}, errTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return result{}, checkErr("cannot reach GitHub: "+requestFailure(err), err)
	}
	if int64(len(body)) > maxBody {
		return result{}, errTooLarge
	}
	rel, err := parseRelease(body)
	if err != nil {
		return result{}, err
	}
	return result{latest: rel, etag: resp.Header.Get("ETag")}, nil
}

// parseRelease reads GitHub's release object.
func parseRelease(body []byte) (*Release, error) {
	var gr githubRelease
	if err := json.Unmarshal(body, &gr); err != nil || gr.TagName == "" {
		return nil, errNotRelease
	}
	if gr.Draft || gr.Prerelease {
		return nil, errPrerelease
	}
	v, ok := ParseSemver(strings.TrimPrefix(gr.TagName, "v"))
	if !ok {
		return nil, errBadTag
	}
	rel := &Release{Version: v.String(), Tag: gr.TagName, URL: releaseURL(gr), Security: HasSecuritySection(gr.Body)}
	if gr.PublishedAt != nil && !gr.PublishedAt.IsZero() {
		t := gr.PublishedAt.UTC()
		rel.PublishedAt = &t
	}
	return rel, nil
}

// releaseURL is GitHub's html_url when it is an https URL, else the release page built from the tag.
func releaseURL(gr githubRelease) string {
	if u, err := url.Parse(gr.HTMLURL); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
		return u.String()
	}
	return "https://github.com/" + Repo + "/releases/tag/" + url.PathEscape(gr.TagName)
}

// securityRe matches a level-3 "Security" (CHANGELOG.md) or "安全" (CHANGELOG.zh-CN.md) heading.
var securityRe = regexp.MustCompile(`(?im)^ {0,3}###[ \t]+(?:security|安全)[ \t]*#*[ \t]*$`)

// HasSecuritySection reports whether release notes have a "### Security" or "### 安全" heading: the notes are that
// version's CHANGELOG sections, whose Security section lists the vulnerabilities it fixes.
func HasSecuritySection(notes string) bool {
	return securityRe.MatchString(strings.ReplaceAll(notes, "\r\n", "\n"))
}

// maxRedirects is how many redirects one request follows (GitHub redirects a renamed repository).
const maxRedirects = 5

var (
	errTooManyRedirects = errors.New("too many redirects")
	errInsecureRedirect = errors.New("redirect from https to plain http refused")
)

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errTooManyRedirects
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errInsecureRedirect
	}
	return nil
}

// requestFailure says why a request failed in a few fixed words (translated by internal/httpx).
func requestFailure(err error) string {
	var (
		dnsErr  *net.DNSError
		netErr  net.Error
		certErr *tls.CertificateVerificationError
	)
	switch {
	case errors.Is(err, errTooManyRedirects):
		return errTooManyRedirects.Error()
	case errors.Is(err, errInsecureRedirect):
		return errInsecureRedirect.Error()
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timed out"
	case errors.As(err, &dnsErr):
		return "host not found"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE), errors.Is(err, io.EOF),
		errors.Is(err, io.ErrUnexpectedEOF):
		return "the connection closed without a response"
	case errors.As(err, &certErr):
		return "TLS certificate not trusted"
	}
	return "request failed"
}
