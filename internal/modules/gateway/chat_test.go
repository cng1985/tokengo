package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cng1985/tokengo/internal/platform/domain"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/modules/usage"
	"github.com/cng1985/tokengo/internal/platform/config"
)

func chatFixture(t *testing.T) (*gin.Engine, *Gateway) {
	t.Helper()
	root, _ := filepath.Abs("../../..")
	isolate(t)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "fixture-password")
	cfg, e := config.Load([]string{"--config-dir", filepath.Join(root, "configs")})
	if e != nil {
		t.Fatal(e)
	}
	g, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, _ := g.db.DB()
	t.Cleanup(func() { db.Close() })
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model    string
			Stream   bool
			Messages []ChatMessage
			Options  struct {
				Usage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			w.WriteHeader(400)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture-key" {
			http.Error(w, "do-not-leak", 401)
			return
		}
		if in.Model == "broken" {
			io.WriteString(w, "{}")
			return
		}
		if in.Model != "real-model" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/responses":
			io.WriteString(w, `{"status":"completed","output":[{"content":[{"text":"OK"}]}],"usage":{"input_tokens":4,"output_tokens":3,"total_tokens":7}}`)
		case "/embeddings":
			io.WriteString(w, `{"data":[{"embedding":[0.1,0.2]}],"usage":{"prompt_tokens":3,"total_tokens":3}}`)
		case "/chat/completions":
			if !in.Stream {
				io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
				return
			}
			if !in.Options.Usage || len(in.Messages) == 0 {
				w.WriteHeader(400)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			text := "你好"
			if len(in.Messages) == 3 && in.Messages[1].Content == "你好" {
				text = "上下文正确"
			}
			io.WriteString(w, "data: "+`{"choices":[{"delta":{"content":"`+text+`"}}]}`+"\n\n")
			w.(http.Flusher).Flush()
			if in.Messages[len(in.Messages)-1].Content == "stop" {
				<-r.Context().Done()
				return
			}
			io.WriteString(w, "data: "+`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14}}`+"\n\ndata: [DONE]\n\n")
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(up.Close)
	g.providers["OpenAI"] = up.URL
	r := gin.New()
	g.Routes(r)
	return r, g
}
func TestChatAndUsage(t *testing.T) {
	r, g := chatFixture(t)
	call := func(path, token, body string, status int) string {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "do-not-leak") {
			t.Fatalf("%s: got %d, want %d", path, w.Code, status)
		}
		return w.Body.String()
	}
	session := func(path, body string) string {
		var x AccountResponse
		if json.Unmarshal([]byte(call(path, "", body, 200)), &x) != nil || x.Token == "" {
			t.Fatal("login failed")
		}
		return x.Token
	}
	a := session("/api/register", `{"email":"a@example.com","password":"test-password"}`)
	b := session("/api/register", `{"email":"b@example.com","password":"test-password"}`)
	admin := session("/api/login", `{"email":"admin@example.com","password":"fixture-password"}`)
	call("/api/models", a, `{"Name":"real-model","Alias":"chat","Provider":"OpenAI","Key":"fixture-key"}`, 200)
	call("/api/models", a, `{"Name":"real-model","Alias":"bad","Provider":"OpenAI","Key":"wrong"}`, 200)
	call("/api/models", a, `{"Name":"broken","Alias":"broken","Provider":"OpenAI","Key":"fixture-key"}`, 200)
	call("/api/models/test", a, `{"model":"bad"}`, 502)
	call("/api/models/test", a, `{"model":"broken"}`, 502)
	call("/api/models/test", b, `{"model":"chat"}`, 404)
	call("/api/models/test", a, `{"model":"chat","mode":"chat"}`, 200)
	call("/api/models/test", a, `{"model":"chat","mode":"responses"}`, 200)
	call("/api/models/test", a, `{"model":"chat","mode":"embeddings"}`, 200)
	call("/api/chat", a, `{"model":"chat","messages":[]}`, 400)
	body := `{"model":"chat","messages":[{"role":"user","content":"hi"}]}`
	call("/api/chat", b, body, 404)
	if !strings.Contains(call("/api/chat", a, body, 200), "你好") {
		t.Fatal("missing text")
	}
	var tok TokenResponse
	json.Unmarshal([]byte(call("/api/keys", a, "{}", 200)), &tok)
	call("/api/chat", tok.Key, body, 401)
	call("/v1/responses", tok.Key, `{"model":"chat","input":"hello"}`, 200)
	call("/api/admin/usage", a, "", 403)
	call("/api/usage?days=3", a, "", 400)
	stats := func(path, token string) usage.UsageResponse {
		var v usage.UsageResponse
		if e := json.Unmarshal([]byte(call(path, token, "", 200)), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	if stats("/api/usage?global=true", b).Summary.Requests != 0 {
		t.Fatal("usage leak")
	}
	for _, u := range []usage.UsageResponse{stats("/api/usage", a), stats("/api/admin/usage?days=0", admin)} {
		if u.Summary != (usage.Totals{Requests: 7, Failures: 2, Missing: 2, InputTokens: 23, OutputTokens: 11, TotalTokens: 34}) || len(u.Rows) != 5 {
			t.Fatalf("unexpected usage: %+v", u)
		}
	}
	if e := g.db.Model(&usage.Call{}).Where("origin=?", "api").Update("at_unix", 1).Error; e != nil {
		t.Fatal(e)
	}
	if stats("/api/usage?days=1", a).Summary.TotalTokens != 27 {
		t.Fatal("range filter")
	}
	call("/api/usage?group=bad", a, "", 400)
	call("/api/usage?key_id=-1", a, "", 400)
	var project TokenResponse
	json.Unmarshal([]byte(call("/api/keys", a, `{"scope":"project"}`, 200)), &project)
	call("/v1/chat/completions", project.Key, `{"model":"chat","messages":[{"role":"user","content":"hi"}],"stream":true,"stream_options":{"include_usage":true}}`, 200)
	call("/v1/chat/completions", project.Key, body, 200)
	call("/v1/embeddings", tok.Key, `{"model":"chat","input":"hi"}`, 200)
	const grouped = "/api/usage?group=key&days=0"
	for _, u := range []usage.UsageResponse{stats(grouped, a), stats("/api/admin/usage?group=key&days=0", admin)} {
		if len(u.Rows) != 2 || u.Summary.Requests != 4 || u.Summary.TotalTokens != 27 || u.Rows[0].KeyID == 0 || u.Rows[0].KeyLabel != project.Key[:13] || u.Rows[0].TotalTokens != 17 || u.Rows[1].KeyLabel != tok.Key[:13] || u.Rows[1].TotalTokens != 10 {
			t.Fatalf("wrong key breakdown: %+v", u)
		}
	}
	if u := stats("/api/usage?group=key&days=1", a); u.Summary.TotalTokens != 20 {
		t.Fatal("wrong key range")
	}
	keyID := strconv.Itoa(int(stats(grouped, a).Rows[0].KeyID))
	detail := "/api/usage?days=0&key_id=" + keyID
	if stats(detail, b).Summary.Requests != 0 || stats(grouped, b).Summary.Requests != 0 {
		t.Fatal("key stats leak")
	}
	req := httptest.NewRequest("DELETE", "/api/keys/"+keyID, nil)
	req.Header.Set("Authorization", "Bearer "+a)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	call("/v1/chat/completions", project.Key, body, 401)
	if u := stats(detail, a); len(u.Rows) != 1 || u.Rows[0].ModelAlias != "chat" || u.Summary.InputTokens != 12 || u.Summary.OutputTokens != 5 || u.Summary.Requests != 2 {
		t.Fatalf("revoked key history: %+v", u)
	}
	if strings.Contains(call(grouped, a, "", 200), project.Key) {
		t.Fatal("raw key exposed")
	}
}

func TestUsagePagination(t *testing.T) {
	_, g := chatFixture(t)
	stats := usage.New(g.db)
	for i := 0; i < 21; i++ {
		id := strconv.Itoa(i)
		ctx := domain.With(context.Background(), domain.Scope{RequestID: id, ActorID: 1, KeyID: uint(i)})
		x := usage.UsageRequest{Alias: "test-" + id, Provider: "OpenAI", Origin: "api", Counts: &usage.Counts{Input: 1, Total: 1}}
		if _, e := stats.Record(ctx, x); e != nil {
			t.Fatal(e)
		}
		if _, e := stats.Record(ctx, x); e == nil {
			t.Fatal("request counted twice")
		}
	}
	ctx := domain.With(context.Background(), domain.Scope{ActorID: 1})
	if _, e := stats.Search(ctx, usage.UsageSearch{Global: true, Page: 1}); e != usage.ErrDenied {
		t.Fatal("global stats not protected")
	}
	for _, group := range []string{"", "key"} {
		for p := 1; p <= 2; p++ {
			out, e := stats.Search(ctx, usage.UsageSearch{Page: p, Group: group})
			if e != nil || out.Data.Summary.TotalTokens != 21 || out.Data.More != (p == 1) || len(out.Data.Rows) != map[int]int{1: 20, 2: 1}[p] {
				t.Fatalf("invalid page %d: %+v %v", p, out, e)
			}
		}
	}
}
