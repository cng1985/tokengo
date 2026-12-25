package gateway

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"github.com/cng1985/tokengo/internal/platform/domain"

	"golang.org/x/crypto/bcrypt"

	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/response"
)

type failure struct {
	status int
	msg    string
}

func (e failure) Error() string { return e.msg }

var denied = failure{403, "需要管理员权限"}
var invalid = failure{400, "参数错误"}
var readFailed = failure{500, "读取失败"}

func mutation(e error) (response.Response[MutationResponse], error) {
	if e != nil {
		return response.Response[MutationResponse]{}, failure{409, "操作失败，请检查记录是否存在或别名重复"}
	}
	return response.OK(MutationResponse{true}), nil
}
func (g *Resource) SignIn(ctx context.Context, x AccountRequest) (response.Response[AccountResponse], error) {
	var empty response.Response[AccountResponse]
	if len(x.Password) < 8 || len(x.Password) > 72 {
		return empty, failure{400, "密码长度应为 8–72 字节"}
	}
	email := strings.ToLower(strings.TrimSpace(x.Email))
	if a, e := mail.ParseAddress(email); (x.Register || email != defaultAdmin) && (e != nil || a.Address != email || len(email) > 254) {
		return empty, failure{400, "邮箱格式错误"}
	}
	var u User
	if x.Register {
		hash, e := bcrypt.GenerateFromPassword([]byte(x.Password), bcrypt.DefaultCost)
		if e != nil {
			return empty, failure{500, "注册失败"}
		}
		u = User{Email: email, Password: hash}
	} else {
		var e error
		u, e = g.find(ctx, email)
		if e != nil || bcrypt.CompareHashAndPassword(u.Password, []byte(x.Password)) != nil || u.Disabled || (x.Admin || email == defaultAdmin) && !u.Admin {
			return empty, failure{401, "账号或密码有误，或无访问权限"}
		}
	}
	raw := random()
	if e := g.signIn(ctx, u, raw, x.Register); e != nil {
		if x.Register {
			return empty, failure{409, "邮箱已注册或无法注册"}
		}
		return empty, failure{500, "会话创建失败"}
	}
	return response.OK(AccountResponse{raw}), nil
}

var aliasPattern = regexp.MustCompile("^[a-zA-Z0-9._:/-]{1,100}$")

func (g *Resource) Save(ctx context.Context, x ModelRequest) (response.Response[MutationResponse], error) {
	if !auth.Allowed(ctx, auth.ModelWrite) {
		return response.Response[MutationResponse]{}, denied
	}
	if !aliasPattern.MatchString(x.Alias) || !aliasPattern.MatchString(x.Name) || g.providers[x.Provider] == "" || len(x.Key) > 4096 || strings.ContainsAny(x.Key, " \r\n\t") || x.Key == "" && x.ID == 0 {
		return response.Response[MutationResponse]{}, failure{400, "请检查服务商、模型名称、别名或密钥"}
	}
	err := g.save(ctx, x)
	if errors.Is(err, multiple) {
		return response.Response[MutationResponse]{}, failure{409, "多个连接请在供应商模型中分别编辑"}
	}
	return mutation(err)
}
func (g *Resource) Delete(ctx context.Context, x DeleteRequest) (response.Response[MutationResponse], error) {
	perm := auth.ModelWrite
	if x.Kind == "keys" {
		perm = auth.TokenWrite
	}
	if !auth.Allowed(ctx, perm) {
		return response.Response[MutationResponse]{}, denied
	}
	if x.Kind != "keys" && x.Kind != "models" && x.Kind != "suppliers" && x.Kind != "unified" && x.Kind != "bindings" {
		return response.Response[MutationResponse]{}, invalid
	}
	err := g.remove(ctx, x)
	if errors.Is(err, linked) {
		return response.Response[MutationResponse]{}, failure{409, "该供应商仍有关联模型，请先删除对应连接"}
	}
	return mutation(err)
}
func (g *Resource) SetStatus(ctx context.Context, x AccountStatusRequest) (response.Response[MutationResponse], error) {
	if !auth.Allowed(ctx, auth.ManageUsers) {
		return response.Response[MutationResponse]{}, denied
	}
	if x.Disabled == nil {
		return response.Response[MutationResponse]{}, invalid
	}
	return mutation(g.status(ctx, x))
}
func (g *Resource) Accounts(ctx context.Context, x AccountSearch) (response.Response[AccountListResponse], error) {
	var empty response.Response[AccountListResponse]
	if !auth.Allowed(ctx, auth.ReadAudit) || !auth.Allowed(ctx, auth.ManageUsers) {
		return empty, denied
	}
	if x.Page < 1 {
		x.Page = 1
	}
	if x.Page > 1000000 || len(x.Query) > 254 || (x.Status != "" && x.Status != "active" && x.Status != "disabled") {
		return empty, invalid
	}
	out, e := g.accounts(ctx, x)
	if e != nil {
		return empty, readFailed
	}
	return response.OK(out), nil
}
func (g *Resource) Issue(ctx context.Context, x TokenRequest) (response.Response[TokenResponse], error) {
	if !auth.Allowed(ctx, auth.TokenWrite) {
		return response.Response[TokenResponse]{}, denied
	}
	prefix := "sk-tg-"
	switch x.Scope {
	case "", "inference":
	case "project":
		prefix += "p-"
	case "management":
		prefix += "m-"
	default:
		return response.Response[TokenResponse]{}, failure{400, "密钥权限无效"}
	}
	raw := prefix + random()
	if e := g.issue(ctx, raw); e != nil {
		return response.Response[TokenResponse]{}, failure{409, "签发失败"}
	}
	return response.OK(TokenResponse{raw}), nil
}
func (g *Resource) Logout(ctx context.Context, x LogoutRequest) (response.Response[MutationResponse], error) {
	if !auth.Allowed(ctx, auth.Self) {
		return response.Response[MutationResponse]{}, denied
	}
	return mutation(g.logout(ctx, x.Digest))
}
func (g *Resource) Profile(ctx context.Context, _ ProfileRequest) (response.Response[ProfileResponse], error) {
	var empty response.Response[ProfileResponse]
	if !auth.Allowed(ctx, auth.Self) {
		return empty, denied
	}
	out, e := g.profile(ctx)
	if e != nil {
		return empty, readFailed
	}
	out.Catalog.Providers = g.providers
	return response.OK(out), nil
}
func (g *Resource) Models(ctx context.Context, _ ModelSearch) (response.Response[ModelsResponse], error) {
	var empty response.Response[ModelsResponse]
	if !auth.Allowed(ctx, auth.Invoke) {
		return empty, denied
	}
	out, e := g.models(ctx)
	if e != nil {
		return empty, readFailed
	}
	return response.OK(ModelsResponse{out}), nil
}
func (g *Resource) Forward(ctx context.Context, x ProxyRequest) (response.Response[ProxyResponse], error) {
	var empty response.Response[ProxyResponse]
	if !auth.Allowed(ctx, auth.Invoke) {
		return empty, denied
	}
	if x.Method == "" {
		x.Method = "POST"
	}
	if !ai.Supported(x.Method, x.Endpoint) {
		return empty, failure{404, "TokenGo 未匹配到该接口，请检查服务版本及路由清单"}
	}
	if !ai.Allowed(domain.From(ctx).APILevel, x.Method, x.Endpoint) {
		return empty, failure{403, "当前密钥权限不足，请检查项目或管理权限"}
	}
	m, key, e := g.resolve(ctx, &x)
	if e != nil {
		return empty, e
	}
	result := response.OK(ProxyResponse{Provider: m.Provider, Alias: m.Alias})
	request := ai.Request{
		Trace:         g.debug.trace(ctx, m, x),
		PersonalTrace: g.personal.trace(ctx, m, x),
		Method:        x.Method, Form: x.Form, Raw: x.Raw, Headers: x.Headers, Query: x.Query,
		Endpoint: x.Endpoint, BaseURL: g.providers[m.Provider], Key: key, Model: m.Name, Body: x.Body,
	}
	if x.Endpoint == "/chat/completions" && x.allowBridge && ai.Allowed(domain.From(ctx).APILevel, "POST", "/responses") {
		request.CheckResponses = func(ctx context.Context) bool {
			return g.checkResponses(ctx, m, request)
		}
	}
	upstream, rejection, e := ai.Send(ctx, g.client, request)
	if e != nil {
		return result, failure{502, "无法连接上游服务"}
	}
	result.Data.Upstream = upstream
	result.Data.Rejection = rejection
	return result, nil
}
