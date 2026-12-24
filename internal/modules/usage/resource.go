package usage

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/domain"
	"github.com/cng1985/tokengo/internal/platform/response"
)

type Resource struct{ repo repository }

func New(db *gorm.DB) Resource { return Resource{repository{db}} }

var ErrDenied = errors.New("access denied")
var ErrRange = errors.New("invalid range")

func (r Resource) Record(ctx context.Context, x UsageRequest) (response.Response[RecordResponse], error) {
	if !auth.Allowed(ctx, auth.Invoke) || domain.From(ctx).RequestID == "" {
		return response.Response[RecordResponse]{}, ErrDenied
	}
	if e := r.repo.insert(ctx, x); e != nil {
		return response.Response[RecordResponse]{}, e
	}
	return response.OK(RecordResponse{}), nil
}
func (r Resource) Search(ctx context.Context, x UsageSearch) (response.Response[UsageResponse], error) {
	var empty response.Response[UsageResponse]
	if !auth.Allowed(ctx, auth.Self) || x.Global && !auth.Allowed(ctx, auth.ReadUsage) {
		return empty, ErrDenied
	}
	if x.Group != "" && x.Group != "key" {
		return empty, ErrRange
	}
	if x.Page < 1 || x.Page > 1000000 || x.Days != 0 && x.Days != 1 && x.Days != 7 && x.Days != 30 {
		return empty, ErrRange
	}
	out, e := r.repo.query(ctx, x)
	if e != nil {
		return empty, e
	}
	return response.OK(out), nil
}
