package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestClientBaseURL(t *testing.T) {
	r, g := chatFixture(t)
	var calls atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in struct{ Model string }
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-key" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Model != "real-model" {
			t.Error("incorrect upstream route")
		}
		switch r.URL.Query().Get("case") {
		case "model":
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"code":"model_not_found","message":"fixture-key"}}`)
		case "unknown":
			w.WriteHeader(404)
			io.WriteString(w, "fixture-key")
		default:
			io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		}
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL + "/v1"
	call := func(path, key, body string, want int, code string) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "fixture-key") {
			t.Fatalf("%s got %d want %d or leaked secret", path, w.Code, want)
		}
		if code != "" {
			var out struct {
				Error struct{ Code, Message string }
			}
			if json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Error.Code != code || w.Header().Get("X-Request-ID") == "" || !strings.Contains(out.Error.Message, w.Header().Get("X-Request-ID")) {
				t.Fatalf("%s missing diagnostic %s", path, code)
			}
		}
		return w.Body.String()
	}
	var a AccountResponse
	json.Unmarshal([]byte(call("/api/register", "", `{"email":"client@example.org","password":"fixture-password"}`, 200, "")), &a)
	call("/api/models", a.Token, `{"Name":"real-model","Alias":"gpt-6.3-astra","Provider":"OpenAI","Key":"fixture-key"}`, 200, "")
	var token TokenResponse
	json.Unmarshal([]byte(call("/api/keys", a.Token, "{}", 200, "")), &token)
	key := token.Key
	const body = `{"model":"gpt-6.3-astra","messages":[{"role":"user","content":"你好"}]}`
	t.Run("web", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/chat", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.Token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Errorf("web chat got %d %s", w.Code, w.Body.String())
		}
	})
	paths := []string{"/v1", "/v1/", "/v1/chat/completions", "/v1/v1/chat/completions", "/v1//chat/completions", "/v1/chat/completions/", "/chat/completions", "/v1//v1/chat/completions"}
	for _, path := range paths {
		call(path, key, body, 200, "")
		call(path, a.Token, body, 401, "")
	}
	for _, path := range []string{"/v1", "/v1/", "/models", "/v1/v1/models", "/v1/models/"} {
		if !strings.Contains(call(path, key, "", 200, ""), "gpt-6.3-astra") {
			t.Fatal("alias missing")
		}
	}
	call("/v1", key, `{"model":"gpt-6.3-astra","input":"hi"}`, 400, "")
	call("/v1/chat/completions", key, `{"model":"unknown"}`, 404, "alias_not_found")
	call("/v1/v1/organization/users", key, "", 404, "endpoint_not_found")
	call("/v1/../chat/completions", key, body, 404, "endpoint_not_found")
	call("/v1/chat/completions?case=model", key, body, 404, "model_not_found")
	call("/v1/chat/completions?case=unknown", key, body, 404, "upstream_not_found")
	if int(calls.Load()) != len(paths)+3 {
		t.Error("unexpected retry or local rejection forwarded")
	}
}
