package gateway

import (
	"encoding/json"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/cng1985/tokengo/internal/platform/ai"
)

type AccountRequest struct {
	Email, Password string
	Admin           bool
	Register        bool `json:"-"`
}
type AccountResponse struct {
	Token string `json:"token"`
}
type AccountSimple struct {
	ID              uint
	Email           string
	Admin, Disabled bool
	CreatedAt       time.Time
}
type AccountSearch struct {
	Status string
	Query  string
	Page   int
}
type AccountStatusRequest struct {
	ID       uint `json:"-"`
	Disabled *bool
}
type AuditSimple struct {
	ID, UserID uint
	Action     string
	CreatedAt  time.Time
}
type AccountSummary struct {
	Total    int64 `json:"total"`
	Disabled int64 `json:"disabled"`
}
type AccountListResponse struct {
	Summary AccountSummary  `json:"summary"`
	Users   []AccountSimple `json:"users"`
	Events  []AuditSimple   `json:"events"`
	Total   int64           `json:"total"`
}
type ModelRequest struct {
	ID                         uint
	Alias, Name, Provider, Key string
}
type ModelSimple struct {
	ID, UserID            uint
	Alias, Provider, Name string
	CreatedAt             time.Time
}
type ModelSearch struct{ Alias string }
type TokenSimple struct {
	ID, UserID uint
	Session    bool
	Label      string
	Expires    int64
	CreatedAt  time.Time
}
type UnifiedSimple struct {
	ID           uint
	Title, Alias string
	WindowSize   int
	Disabled     bool
}
type SupplierSimple struct {
	ID              uint
	Label, Provider string
	Disabled        bool
}
type CatalogResponse struct {
	Unified   []UnifiedSimple   `json:"unified"`
	Suppliers []SupplierSimple  `json:"suppliers"`
	Bindings  []Binding         `json:"bindings"`
	Providers map[string]string `json:"providers"`
}
type CatalogRequest struct {
	Kind                                     string `json:"-"`
	ID, ModelID, SupplierID                  uint
	Title, Alias, Label, Provider, Key, Name string
	WindowSize, Priority                     int
	Disabled                                 bool
}
type ProfileResponse struct {
	Catalog CatalogResponse `json:"catalog"`
	User    AccountSimple   `json:"user"`
	Models  []ModelSimple   `json:"models"`
	Keys    []TokenSimple   `json:"keys"`
}
type TokenResponse struct {
	Key string `json:"key"`
}
type DeleteRequest struct {
	Kind string
	ID   uint
}
type MutationResponse struct {
	OK bool `json:"ok"`
}
type TokenRequest struct {
	Scope string `json:"scope"`
}
type ProfileRequest struct{}
type LogoutRequest struct {
	Digest string `json:"-"`
}
type ModelsResponse struct{ Models []ModelSimple }
type ProxyRequest struct {
	allowBridge                    bool
	BindingID                      uint
	Method, Endpoint, Alias, Query string
	Headers                        http.Header
	Form                           *multipart.Form
	Raw                            []byte
	Body                           map[string]json.RawMessage
}
type ProxyResponse struct {
	Rejection       ai.Rejection   `json:"-"`
	Provider, Alias string         `json:"-"`
	Upstream        *http.Response `json:"-"`
}
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type ChatRequest struct {
	Model    string
	Messages []ChatMessage
}
type ModelTestRequest struct {
	Model, Mode string
	BindingID   uint
}
