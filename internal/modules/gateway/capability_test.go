package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/cng1985/tokengo/internal/modules/usage"
)

func TestResponsesFallback(t *testing.T) {
	router, g := chatFixture(t)
	var probes, converted atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Bearer fixture-key" || !strings.Contains(string(raw), `"model":"real-model"`) {
			t.Error("wrong route")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/chat/completions" {
			w.WriteHeader(400)
			which := "default"
			if strings.Contains(string(raw), "reasoning_effort") {
				which = "requested"
			}
			io.WriteString(w, `{"error":{"code":null,"message":"On this model, function tools conflict with the `+which+` 'reasoning_effort' in Chat Completions. For reasoning across tool turns, check whether /v1/responses supports your model and settings.","param":"reasoning_effort","type":"invalid_request_error"}}`)
			return
		}
		if r.URL.Path != "/responses" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if strings.Contains(string(raw), "tokengo_probe") {
			probes.Add(1)
			if strings.Contains(string(raw), "private") || r.Header.Get("Idempotency-Key") != "" {
				t.Error("probe leaked user data")
			}
			if r.Header.Get("OpenAI-Project") == "unsupported" {
				io.WriteString(w, `{"status":"completed","output":[]}`)
				return
			}
			io.WriteString(w, `{"status":"completed","output":[{"type":"function_call","call_id":"call_p","name":"tokengo_probe","arguments":"{\"value\":\"OK\"}"}],"usage":{"input_tokens":2,"output_tokens":1,"total_tokens":3}}`)
			return
		}
		converted.Add(1)
		if !strings.Contains(string(raw), "private") || strings.Contains(string(raw), "reasoning_effort") || r.Header.Get("Idempotency-Key") != "business" {
			t.Error("invalid converted request")
		}
		io.WriteString(w, `{"id":"resp_1","status":"completed","output":[{"type":"function_call","call_id":"c1","name":"lookup","arguments":"{}"}],"usage":{"input_tokens":3,"output_tokens":4,"total_tokens":7}}`)
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL
	send := func(path, key, body, project string, code int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("OpenAI-Project", project)
		req.Header.Set("Idempotency-Key", "business")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		if path == "/v1/chat/completions" && code == 200 && w.Header().Get("X-TokenGo-Upstream-Protocol") != "responses" {
			t.Fatal("missing protocol header")
		}
		return w.Body.String()
	}
	var account AccountResponse
	var key TokenResponse
	json.Unmarshal([]byte(send("/api/register", "", `{"email":"bridge@example.org","password":"test-password"}`, "", 200)), &account)
	send("/api/models", account.Token, `{"Name":"real-model","Alias":"chat","Provider":"OpenAI","Key":"fixture-key"}`, "", 200)
	json.Unmarshal([]byte(send("/api/keys", account.Token, "{}", "", 200)), &key)
	const body = `{"model":"chat","messages":[{"role":"user","content":"private"}],"tools":[{"type":"function","function":{"name":"lookup"}}],"reasoning_effort":"low"}`
	for range 2 {
		result := send("/v1/chat/completions", key.Key, body, "ok", 200)
		if !strings.Contains(result, `"finish_reason":"tool_calls"`) || !strings.Contains(result, `"prompt_tokens":3`) {
			t.Fatal(result)
		}
		send("/v1/chat/completions", key.Key, body, "unsupported", 400)
	}
	if probes.Load() != 2 || converted.Load() != 2 {
		t.Fatal(probes.Load(), converted.Load())
	}
	for path, total := range map[string]int64{"/api/usage?group=key": 14, "/api/usage": 17} {
		var out usage.UsageResponse
		json.Unmarshal([]byte(send(path, account.Token, "", "", 200)), &out)
		if out.Summary.TotalTokens != total {
			t.Fatal(path, out.Summary)
		}
	}
}

func TestProbeCoalescing(t *testing.T) {
	var c capabilityCache
	var n atomic.Int32
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			if !c.check(t.Context(), "model", func() bool { n.Add(1); return true }) {
				t.Error("unexpected failure")
			}
		})
	}
	wg.Wait()
	if n.Load() != 1 {
		t.Fatal(n.Load())
	}
}
