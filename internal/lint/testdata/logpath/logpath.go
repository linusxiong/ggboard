package logpath

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/httpx"
)

func handler(c *gin.Context) {
	slog.Info("miss", "path", c.Request.URL.Path)                          // want logpath
	httpx.Logger(c).Warn("miss", "url", c.Request.URL.String())            // want logpath
	httpx.Logger(c).Warn("miss", slog.String("uri", c.Request.RequestURI)) // want logpath logpath

	httpx.Logger(c).Warn("miss", "path", httpx.LogPath(c), "method", c.Request.Method)
}
