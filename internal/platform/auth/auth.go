package auth

import (
	"context"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

type Permission string

const (
	Self        Permission = "account:self"
	ManageUsers Permission = "account:manage"
	ReadAudit   Permission = "audit:read"
	ReadUsage   Permission = "usage:global"
	ModelWrite  Permission = "model:write"
	TokenWrite  Permission = "token:write"
	Invoke      Permission = "model:invoke"
)

// The existing users.admin column identifies the two supported roles. No role cache.
func Allowed(ctx context.Context, p Permission) bool {
	s := domain.From(ctx)
	if s.ActorID == 0 {
		return false
	}
	switch p {
	case Self, ModelWrite, TokenWrite, Invoke:
		return true
	case ManageUsers, ReadAudit, ReadUsage:
		return s.Admin
	default:
		return false
	}
}
