package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"gorm.io/gorm"
)

var aliasMissing = failure{404, "当前代理密钥所属账号没有该模型别名，请核对 GET /v1/models 返回的 id"}

func (g *Resource) resolve(ctx context.Context, x *ProxyRequest) (Model, []byte, error) {
	var empty Model
	invalid := failure{400, "模型别名无效或与 X-TokenGo-Model 冲突"}
	alias := x.Alias
	selectAlias := func(v string) bool {
		if v == "" || alias != "" && alias != v {
			return false
		}
		alias = v
		return true
	}
	query, err := url.ParseQuery(x.Query)
	if err != nil {
		return empty, nil, failure{400, "查询参数无效"}
	}
	if vs, ok := query["model"]; ok && (len(vs) != 1 || !selectAlias(vs[0])) {
		return empty, nil, invalid
	}
	if strings.HasPrefix(x.Endpoint, "/models/") && !selectAlias(strings.TrimPrefix(x.Endpoint, "/models/")) {
		return empty, nil, invalid
	}
	var session map[string]json.RawMessage
	sessionRaw := x.Body["session"]
	if x.Form != nil {
		if len(x.Form.File["model"]) > 0 || len(x.Form.Value["session"]) > 1 {
			return empty, nil, invalid
		}
		if vs, ok := x.Form.Value["model"]; ok && (len(vs) != 1 || !selectAlias(vs[0])) {
			return empty, nil, invalid
		}
		if vs := x.Form.Value["session"]; len(vs) > 0 {
			sessionRaw = []byte(vs[0])
		}
	}
	if sessionRaw != nil && strings.HasPrefix(x.Endpoint, "/realtime/") && json.Unmarshal(sessionRaw, &session) != nil {
		return empty, nil, invalid
	}
	for _, obj := range []map[string]json.RawMessage{x.Body, session} {
		if raw, ok := obj["model"]; ok {
			var v string
			if json.Unmarshal(raw, &v) != nil || !selectAlias(v) {
				return empty, nil, invalid
			}
		}
	}
	if x.Body["model"] == nil && (x.Form == nil || len(x.Form.Value["model"]) == 0) {
		switch x.Endpoint {
		case "/chat/completions", "/embeddings", "/completions", "/audio/speech", "/audio/transcriptions", "/audio/translations":
			if x.Method == "POST" {
				return empty, nil, failure{400, "请提交包含 model 的请求"}
			}
		}
	}
	if alias == "" {
		models, e := g.models(ctx)
		if e != nil {
			return empty, nil, readFailed
		}
		if len(models) != 1 {
			return empty, nil, failure{400, "请用 X-TokenGo-Model 指定已配置的模型别名"}
		}
		alias = models[0].Alias
	}
	m, e := g.route(ctx, ModelSearch{alias}, x.BindingID)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return empty, nil, aliasMissing
	}
	if e != nil {
		return empty, nil, readFailed
	}
	key, e := g.box.Open(nil, nil, m.Secret, []byte(m.Provider))
	if e != nil {
		return empty, nil, failure{500, "密钥无法读取"}
	}
	if query.Has("model") {
		query.Set("model", m.Name)
		x.Query = query.Encode()
	}
	if strings.HasPrefix(x.Endpoint, "/models/") {
		x.Endpoint = "/models/" + m.Name
	}
	if x.Form != nil && x.Form.Value["model"] != nil {
		x.Form.Value["model"] = []string{m.Name}
	}
	if session["model"] != nil {
		session["model"], _ = json.Marshal(m.Name)
		raw, _ := json.Marshal(session)
		if x.Form != nil {
			x.Form.Value["session"] = []string{string(raw)}
		} else {
			x.Body["session"] = raw
		}
	}
	return m, key, nil
}
