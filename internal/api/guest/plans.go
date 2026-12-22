package guest

import (
	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/httpx"
)

// registerPlans mounts GET /guest/plans: plans with show && sell that still have capacity; capacity figures are never
// exposed. The list comes from memory (plansvc.GuestCache).
// Owner: BE-C commerce. Implement in this file; do not add routes elsewhere.
func registerPlans(g *gin.RouterGroup, a *app.App) {
	p := publicDataOf(a)
	g.GET("/plans", func(c *gin.Context) {
		list, err := p.plans.Get(c.Request.Context())
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		ans, err := p.planAnswer(list)
		if err != nil {
			httpx.Fail(c, err)
			return
		}
		ans.send(c)
	})
}
