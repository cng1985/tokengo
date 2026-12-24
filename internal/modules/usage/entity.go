package usage

type Call struct {
	RequestID                              string `gorm:"primaryKey;size:64"`
	UserID                                 uint   `gorm:"index:owner_time"`
	KeyID                                  uint   `gorm:"not null;default:0;index:key_time"`
	KeyLabel                               string `gorm:"size:13;not null;default:''"`
	AtUnix                                 int64  `gorm:"index:owner_time;index;index:key_time"`
	ModelAlias                             string `gorm:"size:100"`
	Provider                               string `gorm:"size:40"`
	Origin                                 string `gorm:"size:16"`
	Failed                                 int
	Measured                               int
	InputTokens, OutputTokens, TotalTokens int64
}
