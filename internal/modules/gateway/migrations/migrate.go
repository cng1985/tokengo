// Package migrations records completed schema transitions for TokenGo.
package migrations

import (
	"time"

	"gorm.io/gorm"
)

type SchemaVersion struct {
	Version   int `gorm:"primaryKey;autoIncrement:false"`
	AppliedAt time.Time
}

func Apply(db *gorm.DB, entities ...any) error {
	if e := db.AutoMigrate(&SchemaVersion{}); e != nil {
		return e
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if e := tx.Model(&SchemaVersion{}).Where("version = ?", 1).Count(&n).Error; e != nil || n != 0 {
			return e
		}
		if e := tx.AutoMigrate(entities...); e != nil {
			return e
		}
		return tx.Create(&SchemaVersion{1, time.Now().UTC()}).Error
	})
}
