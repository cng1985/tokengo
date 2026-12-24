package gateway

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/mail"
	"path/filepath"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/modules/gateway/migrations"
	"github.com/cng1985/tokengo/internal/platform/config"
	"github.com/cng1985/tokengo/internal/platform/database"

	"net/http"
	"os"
	"strings"
	"time"
)

type Gateway struct{ *Resource }
type Resource struct {
	*Repository
	providers map[string]string
	client    *http.Client
}
type Repository struct {
	cfg *config.Settings
	db  *gorm.DB
	box cipher.AEAD
}

func random() string         { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func digest(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func New(cfg *config.Settings) (*Gateway, error) {
	if e := os.MkdirAll(cfg.Data, 0700); e != nil {
		return nil, e
	}
	key, e := os.ReadFile(filepath.Join(cfg.Data, "master.key"))
	if errors.Is(e, os.ErrNotExist) {
		if _, err := os.Stat(cfg.Database.SQLite.Path); cfg.Database.Driver == "sqlite" && cfg.Database.DSN == "" && !os.IsNotExist(err) {
			return nil, errors.New("restore data/master.key before opening database")
		}
		key = make([]byte, 32)
		rand.Read(key)
		f, err := os.OpenFile(filepath.Join(cfg.Data, "master.key"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, e = f.Write(key)
		if err := f.Close(); e == nil {
			e = err
		}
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
	db, e := database.Open(cfg)
	if e != nil {
		return nil, e
	}
	sql, e := db.DB()
	if e != nil {
		return nil, e
	}
	success := false
	defer func() {
		if !success {
			sql.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if db.Migrator().HasTable(&Model{}) {
		var m Model
		err := db.WithContext(ctx).Select("provider", "secret").First(&m).Error
		if err == nil {
			if _, e := box.Open(nil, nil, m.Secret, []byte(m.Provider)); e != nil {
				return nil, errors.New("cannot decrypt existing model: restore matching master.key")
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if e = migrations.Apply(db.WithContext(ctx), &User{}, &Token{}, &Model{}, &Event{}); e != nil {
		return nil, e
	}
	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	pw := os.Getenv("ADMIN_PASSWORD")
	if email != "" || pw != "" {
		if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 || len(pw) < 12 || len(pw) > 72 {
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
	success = true
	repo := &Repository{cfg: cfg, db: db, box: box}
	resource := &Resource{
		Repository: repo,
		providers: map[string]string{
			"OpenAI":   "https://api.openai.com/v1",
			"DeepSeek": "https://api.deepseek.com/v1",
			"Qwen":     "https://dashscope.aliyuncs.com/compatible-mode/v1",
		},
		client: &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	return &Gateway{Resource: resource}, nil
}
