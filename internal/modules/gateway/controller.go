package gateway

import (
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"message": msg, "type": http.StatusText(status)}})
}
func done(c *gin.Context, e error) {
	if e != nil {
		fail(c, 409, "操作失败，请检查记录是否存在或别名重复")
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
func user(c *gin.Context) User { return c.MustGet("user").(User) }
func (g *Gateway) auth(session bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		var u User
		if !ok || g.db.Table("users").Select("users.*").Joins("JOIN tokens ON tokens.user_id = users.id").Where("tokens.digest=? AND tokens.session=? AND (tokens.expires=0 OR tokens.expires>?) AND users.disabled=false", digest(raw), session, time.Now().Unix()).Take(&u).Error != nil {
			fail(c, 401, "凭证无效或账号已停用")
			return
		}
		c.Set("user", u)
		c.Set("digest", digest(raw))
	}
}
func (g *Gateway) login(c *gin.Context) {
	var x struct {
		Email, Password string
		Admin           bool
	}
	if c.ShouldBindJSON(&x) != nil || len(x.Password) < 8 || len(x.Password) > 72 {
		fail(c, 400, "密码长度应为 8–72 字节")
		return
	}
	email := strings.ToLower(strings.TrimSpace(x.Email))
	a, e := mail.ParseAddress(email)
	if e != nil || a.Address != email || len(email) > 254 {
		fail(c, 400, "邮箱格式错误")
		return
	}
	var u User
	if c.FullPath() == "/api/register" {
		hash, err := bcrypt.GenerateFromPassword([]byte(x.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(c, 500, "注册失败")
			return
		}
		u = User{Email: email, Password: hash}
		if g.db.Create(&u).Error != nil {
			fail(c, 409, "邮箱已注册或无法注册")
			return
		}
	} else if g.db.Where("email=?", email).First(&u).Error != nil || bcrypt.CompareHashAndPassword(u.Password, []byte(x.Password)) != nil || u.Disabled || (x.Admin && !u.Admin) {
		fail(c, 401, "账号或密码有误，或无访问权限")
		return
	}
	raw := random()
	e = g.change(u.ID, c.FullPath(), func(tx *gorm.DB) error {
		if err := tx.Where("session=true AND expires<=?", time.Now().Unix()).Delete(&Token{}).Error; err != nil {
			return err
		}
		return tx.Create(&Token{UserID: u.ID, Digest: digest(raw), Session: true, Expires: time.Now().Add(24 * time.Hour).Unix()}).Error
	})
	if e != nil {
		fail(c, 500, "会话创建失败")
		return
	}
	c.JSON(200, gin.H{"token": raw})
}
func (g *Gateway) Routes(r *gin.Engine) {
	r.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<20)
	})
	r.GET("/healthz", func(c *gin.Context) {
		if g.db.Exec("SELECT 1").Error != nil {
			fail(c, 503, "数据库不可用")
			return
		}
		c.String(200, "ok")
	})
	limiter := rate.NewLimiter(4, 20)
	for _, p := range []string{"/api/register", "/api/login"} {
		r.POST(p, func(c *gin.Context) {
			if !limiter.Allow() {
				fail(c, 429, "请稍后重试")
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			g.login(c)
		})
	}
	a := r.Group("/api", g.auth(true))
	a.POST("/logout", func(c *gin.Context) { done(c, g.db.Where("digest=?", c.GetString("digest")).Delete(&Token{}).Error) })
	a.GET("/me", func(c *gin.Context) {
		u := user(c)
		var models []Model
		var keys []Token
		if g.db.Where("user_id=?", u.ID).Find(&models).Error != nil || g.db.Where("user_id=? AND session=false", u.ID).Find(&keys).Error != nil {
			fail(c, 500, "查询失败")
			return
		}
		c.JSON(200, gin.H{"user": u, "models": models, "keys": keys})
	})
	a.POST("/models", g.saveModel)
	a.POST("/keys", func(c *gin.Context) {
		id := user(c).ID
		raw := "sk-tg-" + random()
		err := g.change(id, "签发密钥 "+raw[:13], func(tx *gorm.DB) error {
			return tx.Create(&Token{UserID: id, Digest: digest(raw), Label: raw[:13]}).Error
		})
		if err != nil {
			done(c, err)
			return
		}
		c.JSON(200, gin.H{"key": raw})
	})
	a.DELETE("/:kind/:id", func(c *gin.Context) {
		uid := user(c).ID
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			fail(c, 400, "ID 错误")
			return
		}
		done(c, g.change(uid, "删除 "+c.Request.URL.Path, func(tx *gorm.DB) error {
			q := tx.Where("user_id=? AND id=?", uid, id)
			switch c.Param("kind") {
			case "keys":
				q = q.Where("session=false").Delete(&Token{})
			case "models":
				q = q.Delete(&Model{})
			default:
				return gorm.ErrRecordNotFound
			}
			if q.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			return q.Error
		}))
	})
	g.admin(a)
	v := r.Group("/v1", g.auth(false))
	v.GET("/models", g.list)
	for _, p := range []string{"/chat/completions", "/responses", "/embeddings"} {
		v.POST(p, g.proxy)
	}
}

var aliasPattern = regexp.MustCompile("^[a-zA-Z0-9._:/-]{1,100}$")

func (g *Gateway) saveModel(c *gin.Context) {
	var x struct {
		ID                         uint
		Alias, Name, Provider, Key string
	}
	if c.ShouldBindJSON(&x) != nil || !aliasPattern.MatchString(x.Alias) || !aliasPattern.MatchString(x.Name) || g.providers[x.Provider] == "" || len(x.Key) > 4096 || strings.ContainsAny(x.Key, " \r\n\t") {
		fail(c, 400, "请检查服务商、模型名称、别名或密钥")
		return
	}
	uid := user(c).ID
	if x.Key == "" && x.ID == 0 {
		fail(c, 400, "请输入上游密钥")
		return
	}
	done(c, g.change(uid, "配置模型 "+x.Alias, func(tx *gorm.DB) error {
		m := Model{UserID: uid}
		if x.ID != 0 {
			if e := tx.Where("user_id=? AND id=?", uid, x.ID).First(&m).Error; e != nil {
				return e
			}
		}
		if x.Key != "" {
			m.Secret = g.box.Seal(nil, nil, []byte(x.Key), []byte(x.Provider))
		} else if x.Provider != m.Provider {
			return gorm.ErrInvalidData
		}
		m.Name = x.Name
		m.Provider = x.Provider
		m.Alias = x.Alias
		return tx.Save(&m).Error
	}))
}
