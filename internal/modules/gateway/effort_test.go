package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestReasoningEffort(t *testing.T) {
	r, g := chatFixture(t)
	post := func(path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	var a AccountResponse
	var k TokenResponse
	json.Unmarshal(post("/api/register", "", `{"email":"effort@example.org","password":"fixture-password"}`).Body.Bytes(), &a)
	if post("/api/models", a.Token, `{"Name":"real-model","Alias":"gpt-6.3-astra","Provider":"OpenAI","Key":"fixture-key"}`).Code != 200 {
		t.Fatal("model")
	}
	json.Unmarshal(post("/api/keys", a.Token, "{}").Body.Bytes(), &k)
	const rejected = `{"error":{"type":"invalid_request_error","code":"invalid_request_error","param":"reasoning_effort","message":"private fixture-key"}}`
	const chat = "/v1/chat/completions"
	const body = `{"model":"gpt-6.3-astra","reasoning_effort":"high","messages":[{"role":"user","content":"你好"}],"max_completion_tokens":88,"stream":true,"stream_options":{"include_usage":true},"tools":[{"type":"function","function":{"name":"lookup"}}]}`
	for _, tc := range []struct {
		name, path, problem string
		first, last, calls  int
	}{
		{"client error", chat, rejected, 400, 200, 2},
		{"null code", chat, `{"error":{"type":"invalid_request_error","code":null,"param":"reasoning_effort"}}`, 400, 200, 2},
		{"unsupported", chat, `{"error":{"param":"reasoning_effort","code":"unsupported_value"}}`, 400, 200, 2},
		{"explicit message", chat, `{"error":{"message":"Unsupported parameter: 'reasoning_effort' is not supported with this model."}}`, 400, 200, 2},
		{"message only", chat, `{"error":{"param":null,"message":"The parameter 'reasoning_effort' is not supported with this model."}}`, 400, 200, 2},
		{"value rejected", chat, `{"error":{"message":"Unsupported value: 'reasoning_effort' does not support 'minimal' with this model."}}`, 400, 200, 2},
		{"explicit field", chat, `{"error":{"message":"reasoning_effort is not supported by this model."}}`, 400, 200, 2},
		{"invalid enum", chat, `{"error":{"param":"reasoning_effort","code":"invalid_enum_value"}}`, 400, 200, 2},
		{"unrelated subject", chat, `{"error":{"message":"Parameter 'temperature' is not supported with 'reasoning_effort'."}}`, 400, 400, 1},
		{"supported", chat, "", 200, 200, 1},
		{"ambiguous", chat, `{"error":{"message":"failed request containing 'reasoning_effort'"}}`, 400, 400, 1},
		{"unrelated", chat, `{"error":{"code":"content_filter","param":"reasoning_effort"}}`, 400, 400, 1},
		{"required", chat, `{"error":{"code":"missing_required_parameter","param":"reasoning_effort"}}`, 400, 400, 1},
		{"second rejection", chat, rejected, 400, 400, 2},
		{"other API", "/v1/responses", rejected, 400, 400, 1},
		{"rate limited", chat, rejected, 429, 429, 1},
		{"unprocessable", chat, rejected, 422, 422, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := attempts.Add(1)
				var got, want map[string]any
				json.Unmarshal([]byte(body), &want)
				want["model"] = "real-model"
				if n > 1 {
					delete(want, "reasoning_effort")
				}
				if json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
					t.Error("request changed unexpectedly")
				}
				status := tc.first
				if n > 1 {
					status = tc.last
				}
				if status != 200 {
					w.WriteHeader(status)
					io.WriteString(w, tc.problem)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"total_tokens\":14}}\n\ndata: [DONE]\n\n")
			}))
			defer up.Close()
			g.providers["OpenAI"] = up.URL
			w := post(tc.path, k.Key, body)
			if w.Code != tc.last || int(attempts.Load()) != tc.calls || strings.Contains(w.Body.String(), "fixture-key") {
				t.Fatalf("status %d, attempts %d", w.Code, attempts.Load())
			}
			if (w.Header().Get("X-TokenGo-Omitted-Parameter") == "reasoning_effort") != (tc.calls == 2) {
				t.Fatal("fallback header")
			}
			if tc.name == "second rejection" && !strings.Contains(w.Body.String(), "本次转发未包含") {
				t.Fatal("misleading retry advice")
			}
			var count int64
			q := g.db.Table("calls").Where("request_id=?", w.Header().Get("X-Request-ID"))
			if tc.last == 200 {
				if !strings.Contains(w.Body.String(), "[DONE]") {
					t.Fatal("stream incomplete")
				}
				q = q.Where("total_tokens=14")
			}
			if q.Count(&count).Error != nil || count != 1 {
				t.Fatal("wrong accounting")
			}
		})
	}
}
