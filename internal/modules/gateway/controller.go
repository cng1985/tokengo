package gateway

import (
	"context"
	"hash/maphash"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"golang.org/x/time/rate"

	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/domain"
	"github.com/cng1985/tokengo/internal/platform/response"
)

func fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": msg, "type": http.StatusText(status)}})
}

// Preserve the published wire format at the HTTP boundary.
func send[T any](c *gin.Context) func(response.Response[T], error) {
	return func(out response.Response[T], err error) {
		if err != nil {
			if e, ok := err.(failure); ok {
				fail(c, e.status, e.msg)
			} else {
				fail(c, 500, "服务异常")
			}
			return
		}
		c.JSON(200, out.Data)
	}
}
func (g *Gateway) auth(session bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !session && !ok && websocket.IsWebSocketUpgrade(c.Request) {
			for _, protocol := range websocket.Subprotocols(c.Request) {
				if raw, ok = strings.CutPrefix(protocol, "openai-insecure-api-key."); ok {
					break
				}
			}
		}
		if !ok {
			fail(c, 401, "凭证无效或账号已停用")
			return
		}
		ctx := c.Request.Context()
		u, e := g.session(ctx, raw, session)
		if e != nil {
			fail(c, 401, "凭证无效或账号已停用")
			return
		}
		scope := domain.From(ctx)
		scope.ActorID = u.ID
		scope.Admin = u.Admin
		if !session {
			scope.KeyID, scope.KeyLabel = u.KeyID, u.KeyLabel
			switch {
			case strings.HasPrefix(raw, "sk-tg-p-"):
				scope.APILevel = "project"
			case strings.HasPrefix(raw, "sk-tg-m-"):
				scope.APILevel = "management"
			}
		}
		c.Request = c.Request.WithContext(domain.With(ctx, scope))
		if !auth.Allowed(c.Request.Context(), auth.Self) {
			fail(c, 403, "无访问权限")
			return
		}

		c.Set("digest", digest(raw))
	}
}
func (g *Gateway) request(c *gin.Context) {
	start := time.Now()
	id := random()[:32]
	c.Header("X-Request-ID", id)
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
	budget, limit := g.cfg.Server.Request, g.cfg.Server.MaxBody
	if c.FullPath() == "/api/chat" {
		budget = g.cfg.Server.SSE
	} else if c.FullPath() == "/v1" || strings.HasPrefix(c.FullPath(), "/v1/") || clientPaths[c.FullPath()] == c.Request.Method {
		budget = g.cfg.Server.SSE
		limit = 16 << 20
		if strings.EqualFold(c.ContentType(), "multipart/form-data") {
			limit = 513 << 20
			_ = http.NewResponseController(c.Writer).SetReadDeadline(time.Now().Add(budget))
		}
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), budget)
	defer cancel()
	c.Request = c.Request.WithContext(domain.With(ctx, domain.Scope{RequestID: id}))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
	c.Next()
	slog.Info("http", "method", c.Request.Method, "error_code", c.GetString("error_code"), "request_id", id, "actor", domain.From(c.Request.Context()).ActorID, "route", c.FullPath(), "status", c.Writer.Status(), "elapsed", time.Since(start))
}
func (g *Gateway) Routes(r *gin.Engine) {
	r.Use(g.request)
	// Bounded per-IP buckets avoid retaining arbitrary client addresses.
	seed := maphash.MakeSeed()
	var buckets [1024]*rate.Limiter
	for i := range buckets {
		buckets[i] = rate.NewLimiter(4, 20)
	}
	for _, p := range []string{"/api/register", "/api/login"} {
		r.POST(p, func(c *gin.Context) {
			if !buckets[maphash.String(seed, c.ClientIP())%1024].Allow() {
				fail(c, 429, "请稍后重试")
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			var x AccountRequest
			if c.ShouldBindJSON(&x) != nil {
				fail(c, 400, "参数错误")
				return
			}
			x.Register = p == "/api/register"
			send[AccountResponse](c)(g.SignIn(c.Request.Context(), x))
		})
	}
	a := r.Group("/api", g.auth(true))
	a.POST("/logout", func(c *gin.Context) {
		send[MutationResponse](c)(g.Logout(c.Request.Context(), LogoutRequest{c.GetString("digest")}))
	})
	a.GET("/me", func(c *gin.Context) {
		send[ProfileResponse](c)(g.Profile(c.Request.Context(), ProfileRequest{}))
	})
	a.POST("/catalog/:kind", permit(auth.ModelWrite), func(c *gin.Context) {
		var x CatalogRequest
		if c.ShouldBindJSON(&x) != nil {
			fail(c, 400, "配置参数无效")
			return
		}
		x.Kind = c.Param("kind")
		send[MutationResponse](c)(g.SaveCatalog(c.Request.Context(), x))
	})
	a.POST("/models", permit(auth.ModelWrite), func(c *gin.Context) {
		var x ModelRequest
		if c.ShouldBindJSON(&x) != nil {
			fail(c, 400, "参数错误")
			return
		}
		send[MutationResponse](c)(g.Save(c.Request.Context(), x))
	})
	a.POST("/keys", permit(auth.TokenWrite), func(c *gin.Context) {
		var x TokenRequest
		if c.Request.ContentLength != 0 && c.ShouldBindJSON(&x) != nil {
			fail(c, 400, "参数错误")
			return
		}
		send[TokenResponse](c)(g.Issue(c.Request.Context(), x))
	})
	a.DELETE("/:kind/:id", func(c *gin.Context) {
		id, e := strconv.ParseUint(c.Param("id"), 10, 63)
		if e != nil {
			fail(c, 400, "ID 错误")
			return
		}
		send[MutationResponse](c)(g.Delete(c.Request.Context(), DeleteRequest{c.Param("kind"), uint(id)}))
	})
	a.GET("/debug", g.myDebug)
	a.POST("/debug", g.myDebug)
	a.GET("/usage", g.stats(false))
	a.POST("/chat", permit(auth.Invoke), g.chat)
	a.POST("/models/test", permit(auth.Invoke), g.testModel)
	g.admin(a)
	for path, method := range clientPaths {
		r.Handle(method, path, g.auth(false), permit(auth.Invoke), g.proxy)
	}
	v := r.Group("/v1", g.auth(false), permit(auth.Invoke))
	v.GET("", g.proxy)
	v.POST("", g.proxy)
	for _, method := range []string{"GET", "POST", "DELETE"} {
		v.Handle(method, "/*path", g.proxy)
	}
}
func permit(p auth.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !auth.Allowed(c.Request.Context(), p) {
			fail(c, 403, "无访问权限")
		}
	}
}
