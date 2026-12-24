package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/fx"
	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/config"
)

func Engine(c *config.Settings) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies(c.Server.Proxies); err != nil {
		return nil, err
	}
	r.Use(gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, _ any) {
		if !c.Writer.Written() {
			c.AbortWithStatus(500)
		} else {
			c.Abort()
		}
	}))
	return r, nil
}
func Static(r *gin.Engine, root fs.FS, prefix string) error {
	index, e := fs.ReadFile(root, "dist/index.html")
	if e != nil || len(index) == 0 {
		return errors.New("build frontend before compiling")
	}
	assets, e := fs.Sub(root, "dist/assets")
	if e != nil {
		return e
	}
	r.StaticFS(prefix+"/assets", http.FS(assets))
	r.GET(prefix+"/", func(c *gin.Context) { c.Data(200, "text/html; charset=utf-8", index) })
	return nil
}
func Fallback(r *gin.Engine, user, admin fs.FS) {
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if c.Request.Method != "GET" || path.Ext(p) != "" || !strings.Contains(c.GetHeader("Accept"), "text/html") {
			c.Status(404)
			return
		}
		for _, v := range []string{"/api", "/v1", "/health", "/healthz", "/assets", "/admin/assets", "/downloads"} {
			if p == v || strings.HasPrefix(p, v+"/") {
				c.Status(404)
				return
			}
		}
		site := user
		if p == "/admin" || strings.HasPrefix(p, "/admin/") {
			site = admin
		}
		b, e := fs.ReadFile(site, "dist/index.html")
		if e != nil {
			c.Status(500)
			return
		}
		c.Data(200, "text/html; charset=utf-8", b)
	})
}
func Start(l fx.Lifecycle, r *gin.Engine, c *config.Settings, db *gorm.DB, shutdown fx.Shutdowner) error {
	sql, e := db.DB()
	if e != nil {
		return e
	}
	var ready atomic.Bool
	r.GET("/health/live", func(c *gin.Context) { c.String(200, "ok") })
	probe := func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if !ready.Load() || sql.PingContext(ctx) != nil {
			c.Status(503)
			return
		}
		c.String(200, "ok")
	}
	r.GET("/health/ready", probe)
	r.GET("/healthz", probe)
	s := c.Server
	srv := &http.Server{Handler: r, ReadHeaderTimeout: s.Header, ReadTimeout: s.Request, IdleTimeout: s.Idle, MaxHeaderBytes: s.MaxHeader, WriteTimeout: s.SSE + s.Request}
	l.Append(fx.Hook{OnStart: func(context.Context) error {
		ln, err := net.Listen("tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
		if err != nil {
			return err
		}
		slog.Info("listening", "addr", ln.Addr(), "profile", c.Profile, "data", c.Data)
		ready.Store(true)
		go func() {
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				ready.Store(false)
				slog.Error("serve failed")
				_ = shutdown.Shutdown(fx.ExitCode(1))
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error {
		ready.Store(false)
		ctx, cancel := context.WithTimeout(ctx, s.Shutdown)
		defer cancel()
		if e := srv.Shutdown(ctx); e != nil {
			srv.Close()
			return e
		}
		return nil
	}})
	return nil
}
