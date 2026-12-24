//go:build sdk

package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Run with the official openai Python package installed. The mock has no external dependencies.
func TestPythonSDK(t *testing.T) {
	script, err := filepath.Abs("../../../scripts/tests/openai_sdk.py")
	if err != nil {
		t.Fatal(err)
	}
	r, g := chatFixture(t)
	replies := map[string]string{
		"POST /chat/completions":     `{"choices":[{"message":{"content":"你好","role":"assistant"},"index":0,"finish_reason":"stop"}]}`,
		"POST /responses":            `{"id":"resp_1","output":[{"type":"message","content":[{"type":"output_text","text":"hello","annotations":[]}],"role":"assistant"}]}`,
		"GET /responses/resp_1":      `{"id":"resp_1","output":[]}`,
		"POST /embeddings":           `{"data":[{"index":0,"object":"embedding","embedding":[0.5]}]}`,
		"POST /completions":          `{"choices":[{"text":"ok"}]}`,
		"POST /moderations":          `{"results":[{"flagged":false}]}`,
		"POST /images/generations":   `{"data":[{"b64_json":"AQI="}]}`,
		"POST /audio/transcriptions": `{"text":"audio"}`,
		"POST /files":                `{"id":"file-1","filename":"test.txt"}`,
		"DELETE /files/file-1":       `{"id":"file-1","deleted":true}`,
		"GET /files/file-1/content":  "abc", "POST /audio/speech": "mp3",
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, e := io.ReadAll(r.Body)
		reply, ok := replies[r.Method+" "+r.URL.Path]
		if !ok || e != nil || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Error("unexpected upstream request", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		if r.Method == "POST" && r.URL.Path != "/files" && !strings.Contains(string(data), "upstream") {
			t.Error("missing model", r.URL.Path)
		}
		if r.URL.Path == "/audio/transcriptions" && !strings.Contains(string(data), "audio-bytes") {
			t.Error("missing file")
		}
		if sdkTools(w, r, data) {
			return
		}
		if strings.HasPrefix(reply, "{") {
			w.Header().Set("Content-Type", "application/json")
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		io.WriteString(w, reply)
	}))
	defer upstream.Close()
	g.providers["OpenAI"] = upstream.URL
	server := httptest.NewServer(r)
	defer server.Close()
	cmd := exec.CommandContext(t.Context(), "python3", script, server.URL)
	out, e := cmd.CombinedOutput()
	t.Log(string(out))
	if e != nil {
		t.Fatal(e)
	}
}

func sdkTools(w http.ResponseWriter, r *http.Request, data []byte) bool {
	if r.URL.Path != "/chat/completions" && r.URL.Path != "/responses" {
		return false
	}
	var req struct {
		Tools    []json.RawMessage
		Choice   json.RawMessage `json:"tool_choice"`
		Parallel bool            `json:"parallel_tool_calls"`
		Stream   bool
		Previous string `json:"previous_response_id"`
		Input    json.RawMessage
		Messages []struct {
			Role    string
			ID      string `json:"tool_call_id"`
			Content string
			Calls   []struct{ ID string } `json:"tool_calls"`
		}
	}
	if json.Unmarshal(data, &req) != nil || len(req.Tools) == 0 && req.Previous == "" {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case req.Previous == "resp_7" && strings.Contains(string(req.Input), "function_call_output") && strings.Contains(string(req.Input), "call_7") && strings.Contains(string(req.Input), `"14"`):
		io.WriteString(w, `{"id":"resp_8","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"14","annotations":[]}]}]}`)
	case len(req.Tools) == 0:
		w.WriteHeader(400)
	case r.URL.Path == "/responses" && string(req.Choice) == `{"name":"lookup","type":"function"}` && !strings.Contains(string(req.Tools[0]), `"function":`):
		io.WriteString(w, `{"id":"resp_7","output":[{"type":"function_call","name":"lookup","call_id":"call_7","arguments":"{\"id\":7}"}]}`)
	case r.URL.Path != "/chat/completions" || !strings.Contains(string(req.Tools[0]), `"function":`):
		w.WriteHeader(400)
	case req.Stream && string(req.Choice) == `{"function":{"name":"lookup"},"type":"function"}`:
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"type":"function","id":"call_7","function":{"name":"lookup","arguments":"{\"id\":"}}]}}]}

data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"7}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]

`)
	case req.Parallel && string(req.Choice) == `"required"`:
		io.WriteString(w, `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"type":"function","id":"call_7","function":{"name":"lookup","arguments":"{\"id\":7}"}},{"type":"function","id":"call_8","function":{"name":"lookup","arguments":"{\"id\":8}"}}]}}]}`)
	case len(req.Messages) == 4 && len(req.Messages[1].Calls) == 2 && req.Messages[2].Role == "tool" && req.Messages[2].ID == "call_7" && req.Messages[2].Content == "14" && req.Messages[3].ID == "call_8" && req.Messages[3].Content == "16":
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"14,16"}}]}`)
	default:
		w.WriteHeader(400)
	}
	return true
}
