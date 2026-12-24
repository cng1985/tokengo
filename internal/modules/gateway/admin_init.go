package gateway

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const defaultAdmin = "admin"

func adminLogin() string {
	login := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	if login == "" {
		return defaultAdmin
	}
	return login
}

func initializeAdmin(db *gorm.DB, dataDir string) error {
	login := adminLogin()
	password := os.Getenv("ADMIN_PASSWORD")
	generate := password == ""
	if generate && login != defaultAdmin {
		return errors.New("set ADMIN_PASSWORD when using a custom ADMIN_EMAIL")
	}
	if !generate && (len(password) < 12 || len(password) > 72) {
		return errors.New("ADMIN_PASSWORD must be 12–72 bytes")
	}
	if login != defaultAdmin {
		addr, err := mail.ParseAddress(login)
		if err != nil || addr.Address != login || len(login) > 254 {
			return errors.New("invalid ADMIN_EMAIL")
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// An existing installation must never acquire a second implicit administrator.
		if generate {
			var count int64
			if e := tx.Model(&User{}).Where("admin = ?", true).Count(&count).Error; e != nil {
				return e
			}
			if count > 0 {
				return nil
			}
		}
		var existing User
		err := tx.Select("id", "admin").Where("email = ?", login).First(&existing).Error
		if err == nil {
			if !existing.Admin {
				return errors.New("administrator login is already registered as a regular user")
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if generate {
			password = rand.Text()
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		u := User{Email: login, Admin: true, Password: hash}
		if err = tx.Create(&u).Error; err != nil {
			return err
		}
		if err = tx.Create(&Event{UserID: u.ID, RequestID: random()[:32], Action: "初始化管理员", Outcome: "success"}).Error; err != nil {
			return err
		}
		if !generate {
			return nil
		}
		// Write last, before commit. Never read an existing file as a credential.
		return writeInitialPassword(filepath.Join(dataDir, "password.txt"), password)
	})
}

func writeInitialPassword(path, password string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists but no administrator was found; move the file aside before retrying", path)
	}
	if err != nil {
		return err
	}
	if _, err = f.WriteString(password + "\n"); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}
