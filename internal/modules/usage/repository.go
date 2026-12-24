package usage

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

type repository struct{ db *gorm.DB }

func (r repository) insert(ctx context.Context, x UsageRequest) error {
	s := domain.From(ctx)
	c := Call{RequestID: s.RequestID, UserID: s.ActorID, AtUnix: time.Now().Unix(), ModelAlias: x.Alias, Provider: x.Provider, Origin: x.Origin}
	if x.Origin == "api" {
		c.KeyID, c.KeyLabel = s.KeyID, s.KeyLabel
	}
	if x.Failed {
		c.Failed = 1
	}
	if n := x.Counts; n != nil {
		c.Measured = 1
		c.InputTokens = n.Input
		c.OutputTokens = n.Output
		c.TotalTokens = n.Total
	}
	return r.db.WithContext(ctx).Create(&c).Error
}

const sums = `COUNT(*) AS requests, COALESCE(SUM(failed),0) AS failures,
 COALESCE(SUM(1-measured),0) AS missing, COALESCE(SUM(input_tokens),0) AS input_tokens,
 COALESCE(SUM(output_tokens),0) AS output_tokens, COALESCE(SUM(total_tokens),0) AS total_tokens`
const modelDims = "user_id, model_alias, provider, origin"

func (r repository) query(ctx context.Context, x UsageSearch) (UsageResponse, error) {
	q := r.db.WithContext(ctx).Model(&Call{})
	if !x.Global {
		q = q.Where("user_id=?", domain.From(ctx).ActorID)
	}
	dims := modelDims
	if x.Group == "key" || x.KeyID != nil {
		q = q.Where("origin = ?", "api")
		if x.KeyID != nil {
			q = q.Where("key_id = ?", *x.KeyID)
		}
		if x.Group == "key" {
			dims = "user_id, key_id, key_label"
		}
	}
	if x.Days > 0 {
		since := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-x.Days)
		q = q.Where("at_unix>=?", since.Unix())
	}
	out := UsageResponse{Rows: []UsageSimple{}}
	if e := q.Session(&gorm.Session{}).Select(sums).Scan(&out.Summary).Error; e != nil {
		return out, e
	}
	e := q.Select(dims + ", " + sums).Group(dims).Order("total_tokens DESC, " + dims).Limit(21).Offset((x.Page - 1) * 20).Scan(&out.Rows).Error
	if len(out.Rows) > 20 {
		out.More = true
		out.Rows = out.Rows[:20]
	}
	return out, e
}
