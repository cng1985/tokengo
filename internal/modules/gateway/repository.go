package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

func (r *Repository) audit(ctx context.Context, action, outcome string) {
	s := domain.From(ctx)
	e := r.db.WithContext(ctx).Create(&Event{UserID: s.ActorID, RequestID: s.RequestID, Action: action, Outcome: outcome}).Error
	if e != nil {
		slog.Error("audit failed", "request_id", s.RequestID, "outcome", outcome, "actor", s.ActorID)
	}
}
func (r *Repository) change(ctx context.Context, action string, op func(*gorm.DB) error) error {
	s := domain.From(ctx)
	if s.ActorID == 0 {
		return errors.New("missing scope")
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := op(tx); err != nil {
			return err
		}
		return tx.Create(&Event{UserID: s.ActorID, RequestID: s.RequestID, Action: action, Outcome: "success"}).Error
	})
	if err != nil {
		r.audit(ctx, action, "rollback")
	}
	return err
}

type identity struct {
	ID, KeyID uint
	Admin     bool
	KeyLabel  string
}

func (r *Repository) session(ctx context.Context, raw string, session bool) (identity, error) {
	var u identity
	e := r.db.WithContext(ctx).Table("users").Select("users.id, users.admin, tokens.id AS key_id, tokens.label AS key_label").Joins("JOIN tokens ON tokens.user_id = users.id").Where("tokens.digest=? AND tokens.session=? AND (tokens.expires=0 OR tokens.expires>?) AND users.disabled=?", digest(raw), session, time.Now().Unix(), false).Take(&u).Error
	return u, e
}
func (r *Repository) find(ctx context.Context, email string) (User, error) {
	var u User
	e := r.db.WithContext(ctx).Where("email=?", email).First(&u).Error
	return u, e
}
func (r *Repository) signIn(ctx context.Context, u User, raw string, register bool) error {
	action := "/api/login"
	if register {
		action = "/api/register"
	}
	s := domain.From(ctx)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if register {
			if e := tx.Create(&u).Error; e != nil {
				return e
			}
		}
		if e := tx.Where("session=? AND expires<=?", true, time.Now().Unix()).Delete(&Token{}).Error; e != nil {
			return e
		}
		if e := tx.Create(&Token{UserID: u.ID, Digest: digest(raw), Session: true, Expires: time.Now().Add(r.cfg.Auth.TTL).Unix()}).Error; e != nil {
			return e
		}
		return tx.Create(&Event{UserID: u.ID, RequestID: s.RequestID, Action: action, Outcome: "success"}).Error
	})
	if err != nil {
		r.audit(ctx, action, "rollback")
	}
	return err
}
func (r *Repository) profile(ctx context.Context) (ProfileResponse, error) {
	var u User
	if e := r.db.WithContext(ctx).Omit("password").Where("id=? AND disabled=?", domain.From(ctx).ActorID, false).First(&u).Error; e != nil {
		return ProfileResponse{}, e
	}
	x := ProfileResponse{User: simple(u), Keys: []TokenSimple{}}
	var err error
	if x.Catalog, err = r.catalog(ctx); err != nil {
		return x, err
	}
	if x.Models, err = r.models(ctx); err != nil {
		return x, err
	}
	err = r.db.WithContext(ctx).Model(&Token{}).Where("user_id=? AND session=?", domain.From(ctx).ActorID, false).Order("id").Find(&x.Keys).Error
	return x, err
}
func (r *Repository) accounts(ctx context.Context, x AccountSearch) (AccountListResponse, error) {
	var out AccountListResponse
	if e := r.db.WithContext(ctx).Model(&User{}).Select("COUNT(*) AS total, COUNT(CASE WHEN disabled THEN 1 END) AS disabled").Scan(&out.Summary).Error; e != nil {
		return out, e
	}
	q := r.db.WithContext(ctx).Model(&User{})
	if x.Query != "" {
		q = q.Where("email LIKE ?", "%"+x.Query+"%")
	}
	if x.Status != "" {
		q = q.Where("disabled = ?", x.Status == "disabled")
	}
	if e := q.Count(&out.Total).Error; e != nil {
		return out, e
	}
	if e := q.Order("id desc").Offset((x.Page - 1) * 20).Limit(20).Find(&out.Users).Error; e != nil {
		return out, e
	}
	e := r.db.WithContext(ctx).Model(&Event{}).Order("id desc").Limit(100).Find(&out.Events).Error
	return out, e
}
func (r *Repository) remove(ctx context.Context, x DeleteRequest) error {
	return r.change(ctx, fmt.Sprintf("删除 /api/%s/%d", x.Kind, x.ID), func(tx *gorm.DB) error {
		q := tx.Where("user_id=? AND id=?", domain.From(ctx).ActorID, x.ID)
		switch x.Kind {
		case "keys":
			q = q.Where("session=?", false).Delete(&Token{})
		case "models", "unified", "suppliers", "bindings":
			return removeCatalog(tx, domain.From(ctx).ActorID, x)
		default:
			return gorm.ErrInvalidData
		}
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}
func (r *Repository) status(ctx context.Context, x AccountStatusRequest) error {
	return r.change(ctx, fmt.Sprintf("账号 #%d 停用=%t", x.ID, *x.Disabled), func(tx *gorm.DB) error {
		q := tx.Model(&User{}).Where("id=? AND admin=?", x.ID, false).Update("disabled", *x.Disabled)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if *x.Disabled {
			return tx.Where("user_id=? AND session=?", x.ID, true).Delete(&Token{}).Error
		}
		return nil
	})
}
func (r *Repository) issue(ctx context.Context, raw string) error {
	return r.change(ctx, "签发密钥 "+raw[:13], func(tx *gorm.DB) error {
		return tx.Create(&Token{UserID: domain.From(ctx).ActorID, Digest: digest(raw), Label: raw[:13]}).Error
	})
}
func (r *Repository) logout(ctx context.Context, hash string) error {
	return r.change(ctx, "退出登录", func(tx *gorm.DB) error {
		return tx.Where("user_id=? AND digest=? AND session=?", domain.From(ctx).ActorID, hash, true).Delete(&Token{}).Error
	})
}

func (r *Repository) debugAudit(ctx context.Context, x DebugRequest) error {
	action := "关闭并清空请求调试"
	if x.UserID != 0 {
		action = fmt.Sprintf("开启请求调试 用户 %d 正文 %t", x.UserID, x.Content)
	}
	return r.change(ctx, action, func(tx *gorm.DB) error {
		if x.UserID == 0 {
			return nil
		}
		return tx.Select("id").Where("id=? AND disabled=?", x.UserID, false).Take(&User{}).Error
	})
}

func (r *Repository) personalDebugAudit(ctx context.Context, action string) error {
	return r.change(ctx, action, func(tx *gorm.DB) error {
		return tx.Select("id").Where("id=? AND disabled=?", domain.From(ctx).ActorID, false).Take(&User{}).Error
	})
}
