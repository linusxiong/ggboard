package admin

import (
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/auth"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/service/siteasset"
)

// Uploaded brand images (docs/BRANDING.md §2). Admin only.
func registerSiteAssets(g *gin.RouterGroup, a *app.App) {
	g.POST("/site/assets", auth.RequireAdmin(a), httpx.LargeBody(siteasset.MaxSize), siteAssetUploadHandler(a))
}

// siteAssetView is the answer of POST /admin/site/assets.
type siteAssetView struct {
	URL         string `json:"url"` // the value to save in logo, logo_dark or favicon
	ContentType string `json:"content_type"`
	Size        int    `json:"size"`
	Width       int    `json:"width"` // 0 = unknown
	Height      int    `json:"height"`
}

// siteAssetUploadHandler: POST /admin/site/assets stores the image in the request body. It changes no setting.
func siteAssetUploadHandler(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The format is decided by the bytes. The header only has to be possible, so that a form upload gets a useful answer.
		if mt, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type")); mt != "" && mt != "application/octet-stream" && !strings.HasPrefix(mt, "image/") {
			httpx.Fail(c, httpx.UnsupportedMediaType("the request body must be the image file itself (Content-Type: image/*)"))
			return
		}
		data, err := io.ReadAll(c.Request.Body)
		if err != nil {
			httpx.Fail(c, httpx.Validation(err))
			return
		}
		store := siteasset.Of(a)
		if store == nil {
			httpx.Fail(c, httpx.NewError(http.StatusServiceUnavailable, httpx.CodeInternal, "shutting down"))
			return
		}
		info, err := store.Save(data, func(run func(*gorm.DB) error) error { return withLiveAdmin(c, a, run) })
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		httpx.Logger(c).Info("site image uploaded", "admin_id", auth.CurrentUser(c).ID, "path", info.Path, "size", info.Size)
		httpx.OK(c, siteAssetView{URL: info.Path, ContentType: info.ContentType, Size: info.Size, Width: info.Width, Height: info.Height})
	}
}
