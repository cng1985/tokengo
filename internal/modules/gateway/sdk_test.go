//go:build sdk

package gateway

import (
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
