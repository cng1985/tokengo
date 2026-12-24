package gateway

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strconv"
)

func (g *Gateway) admin(a *gin.RouterGroup) {
	b := a.Group("/admin", func(c *gin.Context) {
		if !user(c).Admin {
			fail(c, 403, "需要管理员权限")
		}
	})
	b.GET("/users", func(c *gin.Context) {
		var users []User
		var events []Event
		var total int64
		page, _ := strconv.Atoi(c.Query("page"))
		if page < 1 {
			page = 1
		}
		q := g.db.Model(&User{}).Where("email LIKE ?", "%"+c.Query("q")+"%")
		if q.Count(&total).Error != nil || q.Order("id desc").Offset((page-1)*20).Limit(20).Find(&users).Error != nil || g.db.Order("id desc").Limit(100).Find(&events).Error != nil {
			fail(c, 500, "读取失败")
			return
		}
		c.JSON(200, gin.H{"users": users, "total": total, "events": events})
	})
	b.POST("/users/:id", func(c *gin.Context) {
		id, e := strconv.ParseUint(c.Param("id"), 10, 64)
		var x struct{ Disabled *bool }
		if e != nil || c.ShouldBindJSON(&x) != nil || x.Disabled == nil {
			fail(c, 400, "参数错误")
			return
		}
		done(c, g.change(user(c).ID, fmt.Sprintf("账号 #%d 停用=%t", id, *x.Disabled), func(tx *gorm.DB) error {
			q := tx.Model(&User{}).Where("id=? AND admin=false", id).Update("disabled", *x.Disabled)
			if q.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
			if *x.Disabled {
				return tx.Where("user_id=? AND session=true", id).Delete(&Token{}).Error
			}
			return q.Error
		}))
	})
}
