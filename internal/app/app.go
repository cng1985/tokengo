package app

import (
	"context"
	"github.com/cng1985/tokengo/internal/modules/gateway"
	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func Run() {
	gin.SetMode(gin.ReleaseMode)
	fx.New(fx.Provide(gateway.New), fx.Invoke(start)).Run()
}

func start(l fx.Lifecycle, g *gateway.Gateway) {
	r := gin.New()
	r.SetTrustedProxies(nil)
	r.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) { c.AbortWithStatus(500) }))
	g.Routes(r)
	r.GET("/", func(c *gin.Context) { c.File("web/dist/index.html") })
	r.GET("/admin/", func(c *gin.Context) { c.File("web-admin/dist/index.html") })
	r.Static("/assets", "web/dist/assets")
	r.Static("/admin/assets", "web-admin/dist/assets")
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := &http.Server{Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second, WriteTimeout: 11 * time.Minute}
	l.Append(fx.Hook{OnStart: func(context.Context) error {
		ln, e := net.Listen("tcp", addr)
		if e != nil {
			return e
		}
		log.Println("TokenGo", addr)
		go func() {
			if err := s.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Fatal(err)
			}
		}()
		return nil
	}, OnStop: s.Shutdown})
}
