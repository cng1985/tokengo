package usage

type Counts struct {
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
	Total  int64 `json:"total"`
}
type UsageRequest struct {
	Alias, Provider, Origin string
	Failed                  bool
	Counts                  *Counts
}
type UsageSearch struct {
	Days, Page int
	Group      string
	KeyID      *uint
	Global     bool
}
type UsageSimple struct {
	UserID     uint   `json:"user_id,string"`
	KeyID      uint   `json:"key_id,string"`
	KeyLabel   string `json:"key_label"`
	ModelAlias string `json:"alias"`
	Provider   string `json:"provider"`
	Origin     string `json:"origin"`
	Totals     `gorm:"embedded"`
}
type Totals struct {
	Requests     int64 `json:"requests"`
	Failures     int64 `json:"failures"`
	Missing      int64 `json:"missing"`
	InputTokens  int64 `json:"input"`
	OutputTokens int64 `json:"output"`
	TotalTokens  int64 `json:"total"`
}
type UsageResponse struct {
	Summary Totals        `json:"summary"`
	Rows    []UsageSimple `json:"rows"`
	More    bool          `json:"more"`
}
type RecordResponse struct{}
