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
	Query string
	Page  int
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
type AccountListResponse struct {
	Users  []AccountSimple `json:"users"`
	Events []AuditSimple   `json:"events"`
	Total  int64           `json:"total"`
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
type ProfileResponse struct {
	User   AccountSimple `json:"user"`
	Models []ModelSimple `json:"models"`
	Keys   []TokenSimple `json:"keys"`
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
type ModelTestRequest struct{ Model, Mode string }
