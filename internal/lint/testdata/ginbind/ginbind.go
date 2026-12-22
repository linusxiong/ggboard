package ginbind

import (
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"github.com/linusxiong/ggboard/internal/httpx"
)

func handler(c *gin.Context) {
	var in struct{ Email string }
	_ = c.ShouldBind(&in)                                     // want ginbind
	_ = c.Bind(&in)                                           // want ginbind
	_ = c.ShouldBindYAML(&in)                                 // want ginbind
	_ = c.ShouldBindWith(&in, binding.Default("POST", "xml")) // want ginbind ginbind

	_ = httpx.Bind(c, &in)
	_ = c.ShouldBindJSON(&in)
	_ = c.ShouldBindQuery(&in)
}
