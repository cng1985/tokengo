package gateway

import "time"

type User struct {
	ID              uint
	Email           string `gorm:"size:254;uniqueIndex"`
	Password        []byte `json:"-"`
	Admin, Disabled bool
	CreatedAt       time.Time
}
type Token struct {
	ID        uint
	UserID    uint   `gorm:"index"`
	Digest    string `gorm:"size:64;uniqueIndex" json:"-"`
	Session   bool
	Label     string
	Expires   int64
	CreatedAt time.Time
}
type Supplier struct {
	ID       uint
	UserID   uint   `gorm:"uniqueIndex:supplier_label" json:"-"`
	Label    string `gorm:"size:100;uniqueIndex:supplier_label"`
	Provider string `gorm:"size:64"`
	Secret   []byte `json:"-"`
	Disabled bool
}
type Binding struct {
	ID         uint
	UserID     uint   `gorm:"index" json:"-"`
	ModelID    uint   `gorm:"uniqueIndex:model_supplier"`
	SupplierID uint   `gorm:"uniqueIndex:model_supplier;index"`
	Name       string `gorm:"size:100"`
	Priority   int
	Disabled   bool
}
type Model struct {
	Title          string `gorm:"size:100"`
	WindowSize     int    `gorm:"default:0"`
	Disabled       bool   `gorm:"default:false"`
	ID             uint
	UserID         uint   `gorm:"uniqueIndex:route"`
	Alias          string `gorm:"size:100;uniqueIndex:route"`
	Provider, Name string
	Secret         []byte `json:"-"`
	CreatedAt      time.Time
}
type Event struct {
	RequestID string `gorm:"size:64;index" json:"-"`
	Outcome   string `json:"-"`
	ID        uint
	UserID    uint
	Action    string
	CreatedAt time.Time
}
