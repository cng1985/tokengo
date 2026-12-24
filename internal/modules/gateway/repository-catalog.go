package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

// Existing credentials use the provider type as authenticated data.
func (r *Repository) reuse(tx *gorm.DB, uid uint, provider string, key []byte) (Supplier, error) {
	var rows []Supplier
	if err := tx.Where("user_id=? AND provider=?", uid, provider).Order("id").Find(&rows).Error; err != nil {
		return Supplier{}, err
	}
	for _, v := range rows {
		raw, e := r.box.Open(nil, nil, v.Secret, []byte(v.Provider))
		if e != nil {
			return Supplier{}, e
		}
		if bytes.Equal(raw, key) {
			return v, nil
		}
	}
	v := Supplier{UserID: uid, Provider: provider, Label: provider, Secret: r.box.Seal(nil, nil, key, []byte(provider))}
	for n := 2; ; n++ {
		var count int64
		if err := tx.Model(&Supplier{}).Where("user_id=? AND label=?", uid, v.Label).Count(&count).Error; err != nil {
			return Supplier{}, err
		}
		if count == 0 {
			break
		}
		v.Label = fmt.Sprintf("%s #%d", provider, n)
	}
	err := tx.Create(&v).Error
	return v, err
}

func (r *Repository) migrateCatalog(ctx context.Context) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var suppliers []Supplier
		if e := tx.Select("provider", "secret").Find(&suppliers).Error; e != nil {
			return e
		}
		badKey := errors.New("cannot decrypt existing model: restore matching master.key")
		for _, v := range suppliers {
			if _, e := r.box.Open(nil, nil, v.Secret, []byte(v.Provider)); e != nil {
				return badKey
			}
		}
		var models []Model
		if e := tx.Where("secret IS NOT NULL").Order("id").Find(&models).Error; e != nil {
			return e
		}
		for _, m := range models {
			raw, e := r.box.Open(nil, nil, m.Secret, []byte(m.Provider))
			if e != nil {
				return badKey
			}
			v, e := r.reuse(tx, m.UserID, m.Provider, raw)
			if e != nil {
				return e
			}
			if e = tx.Create(&Binding{UserID: m.UserID, ModelID: m.ID, SupplierID: v.ID, Name: m.Name, Priority: 100}).Error; e != nil {
				return e
			}
			if e = tx.Model(&m).Updates(map[string]any{"title": m.Alias, "provider": "", "name": "", "secret": nil}).Error; e != nil {
				return e
			}
		}
		return nil
	})
}
func (r *Repository) catalog(ctx context.Context) (CatalogResponse, error) {
	uid := domain.From(ctx).ActorID
	tx := r.db.WithContext(ctx)
	out := CatalogResponse{Unified: []UnifiedSimple{}, Suppliers: []SupplierSimple{}, Bindings: []Binding{}}
	if e := tx.Model(&Model{}).Select("id", "title", "alias", "window_size", "disabled").Where("user_id=?", uid).Order("id").Find(&out.Unified).Error; e != nil {
		return out, e
	}
	if e := tx.Model(&Supplier{}).Select("id", "provider", "label", "disabled").Where("user_id=?", uid).Order("id").Find(&out.Suppliers).Error; e != nil {
		return out, e
	}
	err := tx.Where("user_id=?", uid).Order("priority,id").Find(&out.Bindings).Error
	return out, err
}

func (r *Repository) active(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table("models AS m").
		Joins("JOIN bindings AS b ON b.model_id=m.id AND b.user_id=m.user_id").
		Joins("JOIN suppliers AS s ON s.id=b.supplier_id AND s.user_id=m.user_id").
		Where("m.user_id=? AND m.disabled=? AND b.disabled=? AND s.disabled=?", domain.From(ctx).ActorID, false, false, false).
		Order("m.id,b.priority,b.id")
}

const modelFields = "m.id,m.user_id,m.alias,m.created_at,s.provider,b.name"

func (r *Repository) models(ctx context.Context) ([]ModelSimple, error) {
	var rows []Model
	err := r.active(ctx).Select(modelFields).Find(&rows).Error
	out := make([]ModelSimple, 0, len(rows))
	for _, m := range rows {
		if len(out) == 0 || out[len(out)-1].ID != m.ID {
			out = append(out, modelSimple(m))
		}
	}
	return out, err
}
func (r *Repository) route(ctx context.Context, x ModelSearch, bindingID uint) (Model, error) {
	q := r.active(ctx).Select(modelFields+",s.secret").Where("m.alias=?", x.Alias)
	if bindingID != 0 {
		q = q.Where("b.id=?", bindingID)
	}
	var m Model
	err := q.Take(&m).Error
	return m, err
}

// Serialize related mutations for one owner, including checks before deletion.
func lockCatalog(tx *gorm.DB, uid uint) error {
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id=?", uid).Take(&User{}).Error
}

func (r *Repository) saveCatalog(ctx context.Context, x CatalogRequest) error {
	uid := domain.From(ctx).ActorID
	return r.change(ctx, "保存 "+x.Kind, func(tx *gorm.DB) error {
		if err := lockCatalog(tx, uid); err != nil {
			return err
		}
		switch x.Kind {
		case "unified":
			m := Model{UserID: uid}
			if x.ID != 0 {
				if e := tx.Where("user_id=? AND id=?", uid, x.ID).Take(&m).Error; e != nil {
					return e
				}
			}
			m.Title, m.Alias, m.WindowSize, m.Disabled = x.Title, x.Alias, x.WindowSize, x.Disabled
			if e := tx.Save(&m).Error; e != nil {
				return e
			}
			if x.SupplierID == 0 {
				return nil
			}
			x.ModelID, x.Priority, x.Disabled = m.ID, 100, false
		case "suppliers":
			v := Supplier{UserID: uid}
			if x.ID != 0 {
				if e := tx.Where("user_id=? AND id=?", uid, x.ID).Take(&v).Error; e != nil {
					return e
				}
				if v.Provider != x.Provider {
					return gorm.ErrInvalidData
				}
			}
			v.Label, v.Provider, v.Disabled = x.Label, x.Provider, x.Disabled
			if x.Key != "" {
				v.Secret = r.box.Seal(nil, nil, []byte(x.Key), []byte(v.Provider))
			}
			return tx.Save(&v).Error
		}
		if e := tx.Select("id").Where("user_id=? AND id=?", uid, x.ModelID).Take(&Model{}).Error; e != nil {
			return e
		}
		if e := tx.Select("id").Where("user_id=? AND id=?", uid, x.SupplierID).Take(&Supplier{}).Error; e != nil {
			return e
		}
		b := Binding{UserID: uid}
		if x.Kind == "bindings" && x.ID != 0 {
			if e := tx.Where("user_id=? AND id=?", uid, x.ID).Take(&b).Error; e != nil {
				return e
			}
		}
		b.ModelID, b.SupplierID, b.Name, b.Disabled, b.Priority = x.ModelID, x.SupplierID, x.Name, x.Disabled, x.Priority
		return tx.Save(&b).Error
	})
}

func removeCatalog(tx *gorm.DB, uid uint, x DeleteRequest) error {
	if err := lockCatalog(tx, uid); err != nil {
		return err
	}
	var row any
	switch x.Kind {
	case "suppliers":
		var n int64
		if err := tx.Model(&Binding{}).Where("user_id=? AND supplier_id=?", uid, x.ID).Count(&n).Error; err != nil {
			return err
		}
		if n != 0 {
			return linked
		}
		row = &Supplier{}
	case "bindings":
		row = &Binding{}
	default:
		if e := tx.Where("user_id=? AND model_id=?", uid, x.ID).Delete(&Binding{}).Error; e != nil {
			return e
		}
		row = &Model{}
	}
	q := tx.Where("user_id=? AND id=?", uid, x.ID).Delete(row)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// Legacy API edits affect only one mapping, never a shared supplier credential.
func (r *Repository) save(ctx context.Context, x ModelRequest) error {
	uid := domain.From(ctx).ActorID
	return r.change(ctx, "配置模型 "+x.Alias, func(tx *gorm.DB) error {
		if err := lockCatalog(tx, uid); err != nil {
			return err
		}
		m := Model{UserID: uid, Title: x.Alias}
		b := Binding{UserID: uid, Priority: 100}
		if x.ID != 0 {
			if e := tx.Where("user_id=? AND id=?", uid, x.ID).Take(&m).Error; e != nil {
				return e
			}
			var rows []Binding
			if e := tx.Where("user_id=? AND model_id=?", uid, x.ID).Limit(2).Find(&rows).Error; e != nil {
				return e
			}
			if len(rows) > 1 {
				return multiple
			}
			if len(rows) == 1 {
				b = rows[0]
			}
			if m.Title == m.Alias {
				m.Title = x.Alias
			}
		}
		if x.Key != "" {
			v, e := r.reuse(tx, uid, x.Provider, []byte(x.Key))
			if e != nil {
				return e
			}
			b.SupplierID = v.ID
		} else if e := tx.Where("id=? AND user_id=? AND provider=?", b.SupplierID, uid, x.Provider).Take(&Supplier{}).Error; e != nil {
			return e
		}
		m.Alias = x.Alias
		if e := tx.Save(&m).Error; e != nil {
			return e
		}
		b.ModelID, b.Name = m.ID, x.Name
		return tx.Save(&b).Error
	})
}
