package app

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"

	"github.com/cng1985/tokengo/internal/modules/gateway"
	"github.com/cng1985/tokengo/internal/platform/server"
	"github.com/cng1985/tokengo/web"
	webadmin "github.com/cng1985/tokengo/web-admin"
)

var Module = fx.Options(fx.Provide(server.Engine), gateway.Module, web.Module, webadmin.Module, fx.Invoke(func(r *gin.Engine) { server.Fallback(r, web.Dist, webadmin.Dist) }, server.Start))
