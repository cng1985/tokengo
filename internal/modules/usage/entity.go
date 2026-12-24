package usage

type Call struct {
	RequestID                              string `gorm:"primaryKey;size:64"`
	UserID                                 uint   `gorm:"index:owner_time"`
	AtUnix                                 int64  `gorm:"index:owner_time;index"`
	ModelAlias                             string `gorm:"size:100"`
	Provider                               string `gorm:"size:40"`
	Origin                                 string `gorm:"size:16"`
	Failed                                 int
	Measured                               int
	InputTokens, OutputTokens, TotalTokens int64
}
