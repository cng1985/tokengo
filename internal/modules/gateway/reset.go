package gateway

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/config"
	"github.com/cng1985/tokengo/internal/platform/database"
)

// ResetAdmin is an offline operator command, never registered as an HTTP route.
func ResetAdmin(c *config.Settings) error {
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	secret := os.Getenv("ADMIN_PASSWORD")
	if email == "" || len(secret) < 12 || len(secret) > 72 {
		return errors.New("provide ADMIN_EMAIL and ADMIN_PASSWORD (12–72 bytes)")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	db, err := database.Open(c)
	if err != nil {
		return err
	}
	sql, err := db.DB()
	if err != nil {
		return err
	}
	defer sql.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u User
		if e := tx.Where("email=? AND admin=?", email, true).First(&u).Error; e != nil {
			return errors.New("administrator not found")
		}
		if e := tx.Model(&u).Update("password", hash).Error; e != nil {
			return e
		}
		if e := tx.Where("user_id=?", u.ID).Delete(&Token{}).Error; e != nil {
			return e
		}
		return tx.Create(&Event{UserID: u.ID, RequestID: random()[:32], Action: "离线重置管理员凭证", Outcome: "success"}).Error
	})
}
