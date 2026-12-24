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

func TestThirdPartyBadRequest(t *testing.T) {
	r, g := chatFixture(t)
	call := func(path, key, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	var account AccountResponse
	w := call("/api/register", "", `{"email":"client@example.com","password":"fixture-password"}`)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &account) != nil {
		t.Fatal("register")
	}
	if call("/api/models", account.Token, `{"Name":"real-model","Alias":"chat","Provider":"OpenAI","Key":"fixture-key"}`).Code != 200 {
		t.Fatal("model")
	}
	var token TokenResponse
	w = call("/api/keys", account.Token, "{}")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &token) != nil {
		t.Fatal("issue")
	}
	for _, tc := range []struct {
		name, body, problem, expected string
		status, calls                 int
	}{
		{"unsupported", `"temperature":0.2`, `{"error":{"code":"unsupported_value","param":"temperature","message":"private body fixture-key"}}`, "temperature", 400, 1},
		{"context", `"max_tokens":200`, `{"error":{"code":"context_length_exceeded","message":"private body"}}`, "上下文", 400, 1},
		{"unknown", `"temperature":1`, `{"error":{"param":"private-key","code":"private-code","message":"fixture-key"}}`, "/chat/completions", 400, 1},
		{"not json", `"temperature":1`, `private: fixture-key`, "/chat/completions", 400, 1},
		{"legacy token limit", `"max_tokens":100`, `{"error":{"param":"max_tokens","code":"unsupported_parameter","message":"Unsupported parameter: 'max_tokens'. Use 'max_completion_tokens' instead."}}`, "OK", 200, 2},
		{"second rejection", `"max_tokens":100`, `{"error":{"param":"max_tokens","code":"unsupported_parameter","message":"Use 'max_completion_tokens' instead."}}`, "max_completion_tokens", 400, 2},
		{"stream preserved", `"stream":true,"stream_options":{"include_usage":true}`, `{"error":{"param":"stream_options","message":"stream_options is only allowed when stream is true"}}`, "stream_options", 400, 1},
		{"conflicting limits", `"max_tokens":100,"max_completion_tokens":90`, `{"error":{"param":"max_tokens","code":"unsupported_parameter","message":"Use 'max_completion_tokens' instead."}}`, "max_tokens", 400, 1},
		{"unused stream options", `"stream":false,"stream_options":{"include_usage":true}`, `{"error":{"param":"stream_options","message":"stream_options is only allowed when stream is true"}}`, "OK", 200, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := attempts.Add(1)
				raw, _ := io.ReadAll(r.Body)
				var params map[string]json.RawMessage
				if json.Unmarshal(raw, &params) != nil || string(params["model"]) != `"real-model"` || !strings.Contains(string(params["messages"]), "private") || r.Header.Get("Authorization") != "Bearer fixture-key" {
					t.Error("request not preserved")
				}
				if n == 1 {
					w.WriteHeader(400)
					io.WriteString(w, tc.problem)
					return
				}
				if tc.name == "second rejection" {
					w.WriteHeader(400)
					io.WriteString(w, `{"error":{"param":"max_completion_tokens","code":"unsupported_parameter","message":"Use 'max_tokens' instead."}}`)
					return
				}
				if tc.name == "legacy token limit" && (params["max_tokens"] != nil || string(params["max_completion_tokens"]) != "100") {
					t.Error("token limit lost")
				}
				if tc.name == "unused stream options" && (params["stream_options"] != nil || string(params["stream"]) != "false") {
					t.Error("stream changed")
				}
				io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
			}))
			defer up.Close()
			g.providers["OpenAI"] = up.URL
			w := call("/v1/chat/completions", token.Key, `{"model":"chat","messages":[{"role":"user","content":"private"}],`+tc.body+`}`)
			var n int64
			if g.db.Table("calls").Where("request_id=?", w.Header().Get("X-Request-ID")).Count(&n).Error != nil || n != 1 {
				t.Fatal("incorrect request accounting")
			}
			got := w.Body.String()
			if w.Code != tc.status || int(attempts.Load()) != tc.calls || !strings.Contains(got, tc.expected) || strings.Contains(got, "private") || strings.Contains(got, "fixture-key") {
				t.Fatalf("status %d attempts %d missing safe response", w.Code, attempts.Load())
			}
			if tc.status == 400 {
				var result struct{ Error struct{ Message string } }
				id := w.Header().Get("X-Request-ID")
				if json.Unmarshal(w.Body.Bytes(), &result) != nil || id == "" || !strings.Contains(result.Error.Message, id) {
					t.Fatal("request id missing")
				}
			}
		})
	}
}
