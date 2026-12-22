package deletebind

import (
	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/httpx"
)

type input struct {
	Password string `json:"password" form:"password"`
}

type handler struct{}

func register(r gin.IRouter, h *handler) {
	r.DELETE("/literal", func(c *gin.Context) {
		var in input
		_ = httpx.Bind(c, &in) // want deletebind
	})
	r.DELETE("/made", remove())
	r.DELETE("/method", h.remove)
	r.DELETE("/ok", removeOK)
	r.POST("/bind", func(c *gin.Context) {
		var in input
		_ = httpx.Bind(c, &in)
	})
}

func remove() gin.HandlerFunc {
	return func(c *gin.Context) {
		var in input
		_ = httpx.Bind(c, &in) // want deletebind
	}
}

func (*handler) remove(c *gin.Context) {
	var in input
	_ = httpx.Bind(c, &in) // want deletebind
}

func removeOK(c *gin.Context) {
	var in input
	_ = httpx.BindQuery(c, &in)
	_ = c.ShouldBindJSON(&in)
}
