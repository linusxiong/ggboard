package etagcompare

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/httpx"
)

func notModified(c *gin.Context, r *http.Request, etag string) bool {
	if strings.Contains(c.GetHeader("If-None-Match"), etag) { // want etagcompare
		return true
	}
	inm := r.Header.Get("If-None-Match")
	if inm == etag { // want etagcompare
		return true
	}
	if inm == "" {
		return false
	}
	return httpx.ETagMatches(inm, etag) || strings.Contains(r.Header.Get("Accept"), "json")
}
