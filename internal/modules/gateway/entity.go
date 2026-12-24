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
type Model struct {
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
