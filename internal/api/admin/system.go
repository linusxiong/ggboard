package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/auth"
	"github.com/linusxiong/ggboard/internal/cache"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/logx"
	"github.com/linusxiong/ggboard/internal/mail"
	"github.com/linusxiong/ggboard/internal/notify"
	"github.com/linusxiong/ggboard/internal/scheduler"
	_ "github.com/linusxiong/ggboard/internal/service/maintenance" // registers traffic_reset, expire_remind, traffic_remind, stats_daily
	statsvc "github.com/linusxiong/ggboard/internal/service/stat"
	"github.com/linusxiong/ggboard/internal/service/update" // also registers the update_check job and its start check
)

// Error codes of POST /admin/system/update/check.
const (
	codeUpdateDisabled    = "update_check_disabled"    // 409
	codeUpdateFailed      = "update_check_failed"      // 502
	codeUpdateUnavailable = "update_check_unavailable" // 503 (only while the server shuts down)
)

// registerSystem mounts /admin/system/* (admin only).
// Owner: BE-E1 admin ops. Implement in this file; do not add routes elsewhere.
func registerSystem(g *gin.RouterGroup, a *app.App) {
	s := g.Group("/system", auth.RequireAdmin(a))
	s.GET("/status", systemStatusHandler(a))
	s.GET("/logs", systemLogsHandler(a))
	s.GET("/update", systemUpdateHandler(a))
	s.POST("/update/check", systemUpdateCheckHandler(a))
}

// updateStatus is update.StatusOf with the stored error in the language of the request (it is kept in English).
func updateStatus(c *gin.Context, a *app.App) update.Status {
	st := update.StatusOf(a)
	st.Error = httpx.Translate(httpx.RequestLocale(c), st.Error)
	return st
}

// systemUpdateHandler is GET /admin/system/update: the running version and the last check (docs/API.md "Panel
// updates"). It never contacts GitHub.
func systemUpdateHandler(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireLiveAdmin(c, a) {
			return
		}
		httpx.OK(c, updateStatus(c, a))
	}
}

// systemUpdateCheckHandler is POST /admin/system/update/check: asks GitHub now (waiting for a check already running)
// and answers the new status. 409 while update_check is off, 502 when GitHub could not be reached or answered with
// an error (the error is stored, the last known release kept).
func systemUpdateCheckHandler(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireLiveAdmin(c, a) {
			return
		}
		adminID := auth.CurrentUser(c).ID
		// The check finishes (bounded by its own 15 s timeout) and is recorded even when the admin leaves the page,
		// instead of storing "canceled" as the result.
		err := update.Of(a).Check(context.WithoutCancel(c.Request.Context()))
		log := httpx.Logger(c)
		var checkErr *update.CheckError
		switch {
		case errors.Is(err, update.ErrDisabled):
			httpx.Fail(c, httpx.NewError(http.StatusConflict, codeUpdateDisabled, "update checks are turned off (update_check)"))
			return
		case errors.Is(err, update.ErrStopped):
			httpx.Fail(c, httpx.NewError(http.StatusServiceUnavailable, codeUpdateUnavailable, "shutting down"))
			return
		case errors.As(err, &checkErr):
			log.Warn("admin update check failed", "admin_id", adminID, "err", err)
			httpx.Fail(c, httpx.NewError(http.StatusBadGateway, codeUpdateFailed, checkErr.Error()))
			return
		case err != nil:
			httpx.Fail(c, err)
			return
		}
		st := updateStatus(c, a)
		latest := ""
		if st.Latest != nil {
			latest = st.Latest.Version
		}
		log.Info("admin checked for panel updates", "admin_id", adminID, "available", st.Available, "latest", latest)
		httpx.OK(c, st)
	}
}

// systemStatus is GET /admin/system/status.
type systemStatus struct {
	Version    string                `json:"version"`
	GoVersion  string                `json:"go_version"`
	Uptime     int64                 `json:"uptime"` // seconds
	DBDriver   string                `json:"db_driver"`
	StartedAt  time.Time             `json:"started_at"`
	Scheduler  []scheduler.JobStatus `json:"scheduler"`
	Mail       mail.QueueStats       `json:"mail"`
	MailQueue  int64                 `json:"mail_queue"` // = mail.pending
	Notify     notify.QueueStats     `json:"notify"`
	Cache      cache.Stats           `json:"cache"`
	Online     systemOnline          `json:"online"`
	Goroutines int                   `json:"goroutines"`
	Memory     systemMemory          `json:"memory"`
}

type systemOnline struct {
	Nodes int `json:"nodes"`
	Users int `json:"users"`
}

type systemMemory struct {
	Alloc uint64 `json:"alloc"` // bytes of live heap objects
	Sys   uint64 `json:"sys"`   // bytes obtained from the OS
}

func systemStatusHandler(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		now := time.Now()
		stats := statsvc.New(a)
		_, onlineNodes, err := stats.NodeCounts(c.Request.Context(), now)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		mailStats := a.Mailer.Stats()
		if !requireLiveAdmin(c, a) {
			return
		}
		httpx.OK(c, systemStatus{
			Version:    a.Version,
			GoVersion:  runtime.Version(),
			Uptime:     int64(now.Sub(a.StartedAt) / time.Second),
			DBDriver:   a.DBDriver(),
			StartedAt:  a.StartedAt,
			Scheduler:  a.Scheduler.Status(),
			Mail:       mailStats,
			MailQueue:  mailStats.Pending,
			Notify:     notify.Stats(a),
			Cache:      a.Cache.Stats(),
			Online:     systemOnline{Nodes: onlineNodes, Users: stats.OnlineUsers()},
			Goroutines: runtime.NumGoroutine(),
			Memory:     systemMemory{Alloc: ms.Alloc, Sys: ms.Sys},
		})
	}
}

// systemLogEntry is one record of GET /admin/system/logs (attrs is always an object).
type systemLogEntry struct {
	Time  time.Time      `json:"time"`
	Level string         `json:"level"`
	Msg   string         `json:"msg"`
	Attrs map[string]any `json:"attrs"`
}

// systemLogsHandler returns the newest buffered log records at or above ?level (default debug: everything),
// at most ?limit (default 200, max logx.DefaultRingSize).
func systemLogsHandler(a *app.App) gin.HandlerFunc {
	type req struct {
		Level string `form:"level" binding:"omitempty,oneof=debug info warn warning error"`
		Limit int    `form:"limit" binding:"omitempty,gte=1,lte=1000"`
	}
	return func(c *gin.Context) {
		var in req
		if err := httpx.BindQuery(c, &in); err != nil {
			httpx.Fail(c, err)
			return
		}
		lvl := slog.LevelDebug
		if in.Level != "" {
			var err error
			if lvl, err = logx.ParseLevel(in.Level); err != nil {
				httpx.Fail(c, httpx.FieldError("level", err.Error()))
				return
			}
		}
		if in.Limit == 0 {
			in.Limit = 200
		}
		var entries []logx.Entry
		if err := withLiveAdmin(c, a, func(_ *gorm.DB) error {
			entries = a.Logs.Entries(lvl, in.Limit)
			return nil
		}); err != nil {
			httpx.Fail(c, err)
			return
		}
		out := make([]systemLogEntry, len(entries))
		for i, e := range entries {
			attrs := e.Attrs
			if attrs == nil {
				attrs = map[string]any{}
			}
			out[i] = systemLogEntry{Time: e.Time, Level: e.Level, Msg: e.Msg, Attrs: attrs}
		}
		httpx.OK(c, out)
	}
}
