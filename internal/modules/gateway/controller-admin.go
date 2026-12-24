package gateway

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/auth"
)

func (g *Gateway) admin(a *gin.RouterGroup) {
	b := a.Group("/admin", func(c *gin.Context) {
		ctx := c.Request.Context()
		if !auth.Allowed(ctx, auth.ManageUsers) || c.Request.Method == "GET" && !auth.Allowed(ctx, auth.ReadAudit) {
			g.audit(ctx, c.FullPath(), "denied")
			fail(c, 403, "需要管理员权限")
			return
		}
	})
	b.GET("/usage", permit(auth.ReadUsage), g.stats(true))
	b.GET("/users", func(c *gin.Context) {
		page, _ := strconv.Atoi(c.Query("page"))
		send[AccountListResponse](c)(g.Accounts(c.Request.Context(), AccountSearch{c.Query("q"), page}))
	})
	b.POST("/users/:id", func(c *gin.Context) {
		id, e := strconv.ParseUint(c.Param("id"), 10, 63)
		var x AccountStatusRequest
		if e != nil || c.ShouldBindJSON(&x) != nil {
			fail(c, 400, "参数错误")
			return
		}
		x.ID = uint(id)
		send[MutationResponse](c)(g.SetStatus(c.Request.Context(), x))
	})
}
