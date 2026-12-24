package webadmin

import (
	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/server"
)

func RegisterStatic(engine *gin.Engine) error { return server.Static(engine, Dist, "/admin") }
