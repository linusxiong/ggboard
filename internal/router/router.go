// Package router assembles the HTTP engine: middleware (httpx.NewEngine), every API package and the
// embedded SPA as the fallback handler.
package router

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/api/admin"
	"github.com/linusxiong/ggboard/internal/api/client"
	"github.com/linusxiong/ggboard/internal/api/guest"
	"github.com/linusxiong/ggboard/internal/api/node"
	"github.com/linusxiong/ggboard/internal/api/passport"
	"github.com/linusxiong/ggboard/internal/api/user"
	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/static"
)

// Packages lists the API packages in registration order. Each Register receives the root router and mounts
// its own paths under httpx.APIPrefix (client and node also mount /s/:token and /soga/api/v1).
var Packages = []httpx.RegisterFunc{
	guest.Register,
	passport.Register,
	user.Register,
	admin.Register,
	client.Register,
	node.Register,
}

// New returns the fully wired engine.
func New(a *app.App) (*gin.Engine, error) {
	spa, err := static.New(a)
	if err != nil {
		return nil, err
	}
	spa.SetBoot(guest.BootData(a))
	e := httpx.NewEngine(a)
	if id := spa.Build(); id != "" {
		// Before any route: gin copies the middleware chain into each route (and the NoRoute chain) as it is added.
		e.Use(buildHeader(id))
	}
	// HEAD too: an open tab that made no API call for a while asks for the build id with one bodiless request.
	e.Match([]string{http.MethodGet, http.MethodHead}, "/healthz", func(c *gin.Context) {
		httpx.OK(c, gin.H{"status": "ok", "version": a.Version, "uptime": time.Since(a.StartedAt).Round(time.Second).String()})
	})
	for _, register := range Packages {
		register(e, a)
	}
	e.NoRoute(spa.Serve)
	return e, nil
}

// buildHeader tags every response with the build id of the served frontend (static.BuildHeader): the SPA notices a
// newer deployment from its API calls without extra requests (web/src/lib/build.ts).
func buildHeader(id string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header(static.BuildHeader, id)
		c.Next()
	}
}
