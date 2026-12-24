package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http"
	"os"
	"strings"
	"time"
)

type Gateway struct {
	db        *gorm.DB
	box       cipher.AEAD
	providers map[string]string
	client    *http.Client
}

func random() string         { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func New() (*Gateway, error) {
	if e := os.MkdirAll("data", 0700); e != nil {
		return nil, e
	}
	key, e := os.ReadFile("data/master.key")
	if errors.Is(e, os.ErrNotExist) {
		if _, err := os.Stat("data/app.db"); !os.IsNotExist(err) {
			return nil, errors.New("restore data/master.key before opening database")
		}
		key = make([]byte, 32)
		rand.Read(key)
		f, err := os.OpenFile("data/master.key", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, e = f.Write(key)
		f.Close()
	}
	if e != nil {
		return nil, e
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	box, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, e
	}
	db, e := gorm.Open(sqlite.Open("data/app.db?_busy_timeout=5000&_journal_mode=WAL"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		return nil, e
	}
	sql, _ := db.DB()
	sql.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&User{}, &Token{}, &Model{}, &Event{}); e != nil {
		return nil, e
	}
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	pw := os.Getenv("ADMIN_PASSWORD")
	if email != "" || pw != "" {
		if email == "" || len(pw) < 12 {
			return nil, errors.New("set ADMIN_EMAIL and ADMIN_PASSWORD (12-72 bytes)")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		var u User
		if err = db.Where("email = ?", email).Attrs(User{Email: email, Password: hash, Admin: true}).FirstOrCreate(&u).Error; err != nil {
			return nil, err
		}
		if !u.Admin {
			return nil, errors.New("admin email already registered as user")
		}
	}
	return &Gateway{db, box, map[string]string{"OpenAI": "https://api.openai.com/v1", "DeepSeek": "https://api.deepseek.com/v1", "Qwen": "https://dashscope.aliyuncs.com/compatible-mode/v1"}, &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (g *Gateway) change(id uint, action string, op func(*gorm.DB) error) error {
	return g.db.Transaction(func(tx *gorm.DB) error {
		if err := op(tx); err != nil {
			return err
		}
		return tx.Create(&Event{UserID: id, Action: action}).Error
	})
}
