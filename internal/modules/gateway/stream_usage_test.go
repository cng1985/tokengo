package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/modules/usage"
)

func TestKeyStreamUsage(t *testing.T) {
	r, g := chatFixture(t)
	request := func(path, key, body string) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}
	var account AccountResponse
	var key TokenResponse
	json.Unmarshal([]byte(request("/api/register", "", `{"email":"meter@example.org","password":"test-password"}`)), &account)
	request("/api/models", account.Token, `{"Name":"real-model","Alias":"chat","Provider":"OpenAI","Key":"fixture-key"}`)
	json.Unmarshal([]byte(request("/api/keys", account.Token, "{}")), &key)
	const path = "/v1/chat/completions"
	const base = `{"model":"chat","messages":[{"role":"user","content":"hi"}],"stream":true`
	for _, options := range []string{"", `,"stream_options":{"include_usage":false}`, `,"stream_options":{"include_usage":true}`} {
		raw := request(path, key.Key, base+options+"}")
		if !strings.Contains(raw, "你好") || !strings.Contains(raw, "[DONE]") || strings.Contains(raw, "total_tokens") != (strings.Contains(options, "true")) {
			t.Fatal("unexpected client stream", raw)
		}
	}
	var attempts atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var data struct {
			Options map[string]bool `json:"stream_options"`
		}
		if json.NewDecoder(req.Body).Decode(&data) != nil || !data.Options["other"] {
			t.Error("lost original option")
		}
		if attempts.Add(1) == 1 {
			if !data.Options["include_usage"] {
				t.Error("missing upstream usage option")
			}
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"param":"stream_options.include_usage","code":"unsupported_parameter"}}`)
			return
		}
		if _, ok := data.Options["include_usage"]; ok {
			t.Error("failed to restore original options")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL
	request(path, key.Key, base+`,"stream_options":{"other":true}}`)
	var out usage.UsageResponse
	json.Unmarshal([]byte(request("/api/usage?group=key", account.Token, "")), &out)
	want := usage.Totals{Requests: 4, Missing: 1, InputTokens: 30, OutputTokens: 12, TotalTokens: 42}
	if attempts.Load() != 2 || len(out.Rows) != 1 || out.Rows[0].Totals != want || out.Summary != want {
		t.Fatalf("wrong usage: %+v", out)
	}
}

func TestMeteredStreamPreservesDeltas(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var obs = usage.Observer{Stream: true}
	delta := "data: " + `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"` + strings.Repeat("x", 66000) + `"}}]}}],"usage":null}` + "\r\n\r\n"
	report := "data: " + `{"choices":[],"usage":{"total_tokens":13}}` + "\r\n\r\n"
	done := "data: [DONE]\r\n\r\n"
	if !relayMeteredStream(c.Writer, strings.NewReader(delta+report+done), &obs) || w.Body.String() != delta+done || obs.Failed || obs.Counts == nil || obs.Counts.Total != 13 {
		t.Fatal("stream delta or usage lost")
	}
}
