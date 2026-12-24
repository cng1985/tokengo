package gateway

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/response"
)

var linked = errors.New("supplier in use")
var multiple = errors.New("multiple links")

func (g *Resource) SaveCatalog(ctx context.Context, x CatalogRequest) (response.Response[MutationResponse], error) {
	var empty response.Response[MutationResponse]
	if !auth.Allowed(ctx, auth.ModelWrite) {
		return empty, denied
	}
	x.Title = strings.TrimSpace(x.Title)
	x.Label = strings.TrimSpace(x.Label)
	switch x.Kind {
	case "unified":
		if x.Title == "" {
			x.Title = x.Alias
		}
		if !aliasPattern.MatchString(x.Alias) || utf8.RuneCountInString(x.Title) > 100 || x.WindowSize < 0 || x.WindowSize > 1000000000 || x.ID != 0 && x.SupplierID != 0 {
			return empty, failure{400, "请检查模型编码、名称和上下文窗口"}
		}
		if x.SupplierID != 0 {
			if x.Name == "" {
				x.Name = x.Alias
			}
			if !aliasPattern.MatchString(x.Name) {
				return empty, invalid
			}
		}
	case "suppliers":
		if x.Label == "" {
			x.Label = x.Provider
		}
		if g.providers[x.Provider] == "" || utf8.RuneCountInString(x.Label) > 100 || x.ID == 0 && x.Key == "" || len(x.Key) > 4096 || strings.ContainsAny(x.Key, " \r\n\t") {
			return empty, failure{400, "请检查供应商名称、类型和 API Key"}
		}
	case "bindings":
		if x.ModelID == 0 || x.SupplierID == 0 || !aliasPattern.MatchString(x.Name) || x.Priority < 0 || x.Priority > 9999 {
			return empty, failure{400, "请选择统一模型、供应商并填写上游模型编码"}
		}
	default:
		return empty, invalid
	}
	if err := g.saveCatalog(ctx, x); err != nil {
		return empty, failure{409, "保存失败，请检查编码、供应商名称或模型连接是否重复，以及配置是否存在"}
	}
	return response.OK(MutationResponse{true}), nil
}
