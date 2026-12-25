package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/domain"
)

func TestDebugSession(t *testing.T) {
	r, g := chatFixture(t)
	call := func(path, token, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s got %d expected %d", path, w.Code, status)
		}
		return w
	}
	login := func(path, email string) string {
		var a AccountResponse
		json.Unmarshal(call(path, "", fmt.Sprintf(`{"email":%q,"password":"fixture-password"}`, email), 200).Body.Bytes(), &a)
		return a.Token
	}
	admin := login("/api/login", "admin@example.com")
	a, b := login("/api/register", "a@example.com"), login("/api/register", "b@example.com")
	var profile ProfileResponse
	json.Unmarshal(call("/api/me", a, "", 200).Body.Bytes(), &profile)
	id := profile.User.ID
	for _, s := range []string{a, b} {
		call("/api/models", s, `{"Alias":"chat","Name":"real-model","Provider":"OpenAI","Key":"fixture-key"}`, 200)
	}
	var token TokenResponse
	json.Unmarshal(call("/api/keys", a, "{}", 200).Body.Bytes(), &token)
	const path = "/api/admin/debug"
	const body = `{"model":"chat","messages":[{"role":"user","content":"private-input"}]}`
	enable := fmt.Sprintf(`{"enabled":true,"user_id":%d}`, id)
	call(path, a, "", 403)
	call(path, b, enable, 403)
	call(path, token.Key, "", 401)
	call(path, admin, `{"enabled":true}`, 400)
	call(path, admin, `{"enabled":true,"user_id":99999}`, 409)
	call("/api/chat", a, body, 200)
	read := func(n int) DebugResponse {
		t.Helper()
		w := call(path, admin, "", 200)
		var s DebugResponse
		if json.Unmarshal(w.Body.Bytes(), &s) != nil || len(s.Entries) != n || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("want %d entries, received %d", n, len(s.Entries))
		}
		for _, v := range []string{token.Key, "fixture-key", "private-secret", "sk-fakekey", "private-cookie"} {
			if strings.Contains(w.Body.String(), v) {
				t.Fatal("credential leak")
			}
		}
		return s
	}
	if read(0).UserID != 0 {
		t.Fatal("enabled by default")
	}
	const self = "/api/debug"
	selfRead := func(session string, n int) DebugResponse {
		t.Helper()
		w := call(self, session, "", 200)
		var result DebugResponse
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Entries) != n || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("invalid personal snapshot", len(result.Entries))
		}
		for _, v := range []string{token.Key, "fixture-key", "private-secret", "sk-fakekey", "private-cookie"} {
			if strings.Contains(w.Body.String(), v) {
				t.Fatal("personal credential leak")
			}
		}
		return result
	}
	if selfRead(a, 0).UserID != 0 {
		t.Fatal("personal logs on by default")
	}
	call(self, token.Key, "", 401)
	call(self, token.Key, `{"enabled":true}`, 401)
	call(self, b, enable, 400)
	call(self, a, `{}`, 400)
	call(self, a, `{"enabled":true}`, 200)
	call(self, b, `{"enabled":true}`, 200)
	call(path, admin, enable, 200)
	call("/api/chat", b, body, 200)
	read(0)
	call("/api/chat", a, body, 200)
	if got := selfRead(a, 1); got.UserID != id || !got.Content || !strings.Contains(string(got.Entries[0].Response), "你好") {
		t.Fatal("missing personal SSE")
	}
	if selfRead(b, 1).UserID == id {
		t.Fatal("shared debug window")
	}
	masked := read(1)
	raw, _ := json.Marshal(masked)
	if strings.Contains(string(raw), "private-input") || strings.Contains(string(raw), "你好") || !strings.Contains(string(raw), "total_tokens") {
		t.Error("default masking")
	}

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		w.Header().Set("Set-Cookie", "private-cookie")
		if strings.Contains(string(raw), "reasoning_effort") {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"param":"reasoning_effort","code":"invalid_request_error","message":"unsupported effort fixture-key sk-fakekey"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL
	w := call("/v1/chat/completions", token.Key, `{"model":"chat","stream":true,"reasoning_effort":"high","messages":[{"role":"user","content":"private-input"}],"extra":{"api_key":"private-secret"}}`, 200)
	entries := selfRead(a, 3).Entries
	if got := read(3); strings.Contains(string(got.Entries[1].Response), "unsupported effort") || !strings.Contains(string(got.Entries[1].Response), "已隐藏") {
		t.Fatal("personal content leaked to masked admin")
	}
	selfRead(b, 1)
	call(path, admin, fmt.Sprintf(`{"enabled":true,"user_id":%d,"content":true}`, id), 200)
	read(0)
	call(self, a, `{"enabled":false}`, 200)
	if selfRead(a, 0).UserID != 0 {
		t.Fatal("personal logs still enabled")
	}
	call("/v1/chat/completions", token.Key, body, 200)
	selfRead(a, 0)
	if !strings.Contains(string(read(1).Entries[0].Response), "你好") {
		t.Fatal("personal stop affected admin")
	}
	call(self, b, `{"enabled":false}`, 200)
	first, last := entries[1], entries[0]
	if first.RequestID != w.Header().Get("X-Request-ID") || last.RequestID != first.RequestID || first.Number != 1 || last.Number != 2 || first.Status != 400 || last.Status != 200 {
		t.Fatal("wrong trace identity")
	}
	if !strings.Contains(string(first.Client), `"model":"chat"`) || !strings.Contains(string(first.Request), "real-model") || !strings.Contains(string(first.Response), "unsupported effort") || !strings.Contains(string(last.Client), "reasoning_effort") || strings.Contains(string(last.Request), "reasoning_effort") || !strings.Contains(string(last.Response), "你好") || !strings.Contains(string(w.Body.Bytes()), "[DONE]") {
		t.Error("retry data")
	}
	call(path, admin, `{"enabled":false}`, 200)
	if read(0).UserID != 0 {
		t.Fatal("not cleared")
	}
	var count int64
	if g.db.Table("events").Where("action LIKE ? AND outcome=?", "%请求调试%", "success").Count(&count).Error != nil || count != 3 {
		t.Error("missing audit")
	}
}

func TestDebugExpiry(t *testing.T) {
	var w debugWindow
	ctx := domain.With(context.Background(), domain.Scope{ActorID: 2})
	x := ProxyRequest{Endpoint: "/chat/completions", Method: "POST"}
	w.reset(2, true, time.Minute)
	old := w.trace(ctx, Model{}, x)
	w.reset(2, true, time.Minute)
	old.Save(ai.Attempt{})
	if len(w.snapshot().Entries) != 0 {
		t.Fatal("stale trace")
	}
	if w.trace(ctx, Model{}, ProxyRequest{Method: "POST", Endpoint: "/organization/admin_api_keys"}) != nil {
		t.Fatal("sensitive endpoint traced")
	}
	current := w.trace(ctx, Model{}, x)
	var wg sync.WaitGroup
	for i := 0; i < 80; i++ {
		wg.Go(func() { current.Save(ai.Attempt{}); w.snapshot() })
	}
	wg.Wait()
	if len(w.snapshot().Entries) != 50 {
		t.Error("bound")
	}
	w.reset(2, true, 5*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if w.snapshot().UserID != 0 || w.trace(ctx, Model{}, x) != nil {
		t.Error("expiry")
	}
}

func TestPersonalWindowLifecycle(t *testing.T) {
	var d personalDebug
	ctx := domain.With(t.Context(), domain.Scope{ActorID: 1})
	x := ProxyRequest{Method: "POST", Endpoint: "/chat/completions"}
	d.set(1, true)
	stale := d.trace(ctx, Model{}, x)
	if stale == nil || !stale.Personal || !stale.Content {
		t.Fatal("personal trace not enabled")
	}
	d.set(1, false)
	d.set(1, true)
	stale.Save(ai.Attempt{})
	if len(d.lookup(1).snapshot().Entries) != 0 {
		t.Fatal("late request appeared after restart")
	}
	current := d.trace(ctx, Model{}, x)
	raw := json.RawMessage(strings.Repeat("x", 1<<20))
	for i := 0; i < 10; i++ {
		current.Save(ai.Attempt{Number: i, Client: raw, Request: raw, Response: raw})
	}
	if got := d.lookup(1).snapshot().Entries; len(got) != 2 || got[0].Number != 9 {
		t.Fatal("incorrect byte budget")
	}
	for id := uint(2); id <= maxPersonalWindows; id++ {
		d.set(id, true)
	}
	if !d.full(maxPersonalWindows+1) || d.full(1) {
		t.Fatal("capacity")
	}
	d.lookup(1).reset(1, true, -time.Minute)
	if d.full(maxPersonalWindows+1) || d.lookup(1) != nil {
		t.Fatal("expired window not reclaimed")
	}
	for id := uint(2); id <= maxPersonalWindows; id++ {
		d.set(id, false)
	}
}
