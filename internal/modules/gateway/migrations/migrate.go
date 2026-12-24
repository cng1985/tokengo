// Package migrations records completed schema transitions for TokenGo.
package migrations

import (
	"time"

	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/modules/usage"
)

type SchemaVersion struct {
	Version   int `gorm:"primaryKey;autoIncrement:false"`
	AppliedAt time.Time
}

func Apply(db *gorm.DB, entities ...any) error {
	if e := db.AutoMigrate(&SchemaVersion{}); e != nil {
		return e
	}
	if err := apply(db, 1, entities...); err != nil {
		return err
	}
	return apply(db, 2, &usage.Call{})
}
func apply(db *gorm.DB, version int, entities ...any) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if e := tx.Model(&SchemaVersion{}).Where("version = ?", version).Count(&n).Error; e != nil || n != 0 {
			return e
		}
		if e := tx.AutoMigrate(entities...); e != nil {
			return e
		}
		return tx.Create(&SchemaVersion{version, time.Now().UTC()}).Error
	})
}

func KeyUsage(db *gorm.DB) error { return apply(db, 4, &usage.Call{}) }

// Catalog adds reusable credentials before converting legacy records.
func Catalog(db *gorm.DB, entities ...any) error { return apply(db, 3, entities...) }
