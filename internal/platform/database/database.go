package database

import (
	"errors"
	"os"

	common "git.nbsaas.com/cng1985/go-common/config"
	"git.nbsaas.com/cng1985/go-common/database"
	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/config"
)

func Open(c *config.Settings) (*gorm.DB, error) {
	if err := os.MkdirAll(c.Data, 0700); err != nil {
		return nil, err
	}
	db, err := database.Open(&common.Config{Database: c.Database})
	if err != nil {
		return nil, errors.New("database connection failed, check driver and configuration")
	}
	return db, nil
}
