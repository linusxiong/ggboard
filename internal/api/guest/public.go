package guest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/httpx"
	plansvc "github.com/linusxiong/ggboard/internal/service/plan"
	"github.com/linusxiong/ggboard/internal/settings"
)

// publicData are the answers of GET /guest/config and GET /guest/plans, kept encoded. The landing page needs both, so
// internal/static also puts them into the HTML (docs/BRANDING.md §5).
type publicData struct {
	settings *settings.Service
	plans    *plansvc.GuestCache

	config   atomic.Pointer[configAnswer]
	planList atomic.Pointer[plansAnswer]
}

type configAnswer struct {
	version uint64 // settings version it was built from
	data    []byte // the encoded Config
	answer
}

type plansAnswer struct {
	of *plansvc.GuestPlans
	answer
}

// publicDataOf returns the App's publicData (nil once a is closed).
func publicDataOf(a *app.App) *publicData {
	plans := plansvc.GuestCacheOf(a) // outside the build function, which must not call Component
	p, _ := a.Component("guest.public", func() any { return &publicData{settings: a.Settings, plans: plans} }).(*publicData)
	return p
}

// bootPlansWait bounds how long a page waits for the plan list. Without it the page is served without plans and asks
// for them itself.
const bootPlansWait = 500 * time.Millisecond

// BootData returns the readers of the encoded `data` of GET /guest/config and GET /guest/plans for the served HTML
// (static.Handler.SetBoot). Both are cheap to call for every request; plans returns nil when the list cannot be read.
func BootData(a *app.App) (config, plans func() []byte) {
	p := publicDataOf(a)
	config = func() []byte {
		c, err := p.configNow()
		if err != nil {
			a.Log.Error("encoding the public configuration failed", "err", err)
			return nil
		}
		return c.data
	}
	plans = func() []byte {
		if l := p.plans.Within(bootPlansWait); l != nil {
			return l.JSON
		}
		return nil
	}
	return config, plans
}

// configNow returns the answer of GET /guest/config, encoded again only after a settings change.
func (p *publicData) configNow() (*configAnswer, error) {
	v := p.settings.Version() // before the values, see settings.Service.Version
	if c := p.config.Load(); c != nil && c.version == v {
		return c, nil
	}
	data, err := json.Marshal(PublicConfig(p.settings))
	if err != nil {
		return nil, err
	}
	c := &configAnswer{version: v, data: data}
	if c.answer, err = newAnswer(append(append([]byte(`{"data":`), data...), '}')); err != nil {
		return nil, err
	}
	p.config.Store(c)
	return c, nil
}

// planAnswer returns the answer of GET /guest/plans for l, encoded again only when the list changed.
func (p *publicData) planAnswer(l *plansvc.GuestPlans) (*plansAnswer, error) {
	if c := p.planList.Load(); c != nil && c.of == l {
		return c, nil
	}
	body := append(append([]byte(`{"data":`), l.JSON...), `,"total":`+strconv.Itoa(l.Total)+`}`...)
	ans, err := newAnswer(body)
	if err != nil {
		return nil, err
	}
	c := &plansAnswer{of: l, answer: ans}
	p.planList.Store(c)
	return c, nil
}

// answer is a JSON response body kept with its gzip encoding and ETag.
type answer struct {
	body, gz []byte
	etag     string // unquoted
}

func newAnswer(body []byte) (answer, error) {
	gz, err := httpx.GzipBytes(body)
	if err != nil {
		return answer{}, fmt.Errorf("guest: gzip: %w", err)
	}
	sum := sha256.Sum256(body)
	return answer{body: body, gz: gz, etag: hex.EncodeToString(sum[:12])}, nil
}

// send answers 304 when the client has this body already. no-cache: a browser keeps it and asks every time.
func (r *answer) send(c *gin.Context) {
	c.Header("ETag", `"`+r.etag+`"`)
	c.Header("Cache-Control", "no-cache")
	if httpx.ETagMatches(c.GetHeader("If-None-Match"), r.etag) {
		c.Writer.Header().Add("Vary", "Accept-Encoding")
		c.Status(http.StatusNotModified)
		return
	}
	httpx.DataPrecompressed(c, http.StatusOK, "application/json; charset=utf-8", r.body, func() []byte { return r.gz })
}
