package gateway

import (
	"context"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"gorm.io/gorm"
)

var Module = fx.Module("gateway", fx.Provide(New, func(g *Gateway) *gorm.DB { return g.db }), fx.Invoke(func(g *Gateway, r *gin.Engine, l fx.Lifecycle) {
	sql, _ := g.db.DB()
	l.Append(fx.Hook{OnStop: func(context.Context) error { return sql.Close() }})
	g.Routes(r)
}))
