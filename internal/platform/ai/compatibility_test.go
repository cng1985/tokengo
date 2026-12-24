package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSequentialChatRejections(t *testing.T) {
	const limit = `{"error":{"param":"max_tokens","code":"unsupported_parameter","message":"Use 'max_completion_tokens' instead."}}`
	const reverse = `{"error":{"param":"max_completion_tokens","code":"unsupported_parameter","message":"Use 'max_tokens' instead."}}`
	const effort = `{"error":{"code":"invalid_request_error","param":"reasoning_effort"}}`
	const options = `{"error":{"param":"stream_options","message":"only allowed when stream is true"}}`
	for _, tc := range []struct {
		name          string
		problems      []string
		status, count int
		omitted       string
	}{
		{"limit then effort", []string{limit, effort}, 200, 3, "reasoning_effort"},
		{"effort then limit", []string{effort, limit}, 200, 3, "reasoning_effort"},
		{"all", []string{options, limit, effort}, 200, 4, "stream_options, reasoning_effort"},
		{"no reversal", []string{limit, reverse}, 400, 2, ""},
		{"no repeat", []string{effort, effort}, 400, 2, "reasoning_effort"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				i := int(calls.Add(1)) - 1
				var got map[string]json.RawMessage
				if json.NewDecoder(r.Body).Decode(&got) != nil || string(got["model"]) != `"real"` || string(got["messages"]) != "[]" {
					t.Error("bad request")
				}
				if i < len(tc.problems) {
					w.WriteHeader(400)
					io.WriteString(w, tc.problems[i])
					return
				}
				if got["reasoning_effort"] != nil || got["max_tokens"] != nil || string(got["max_completion_tokens"]) != "32" || (got["stream_options"] == nil) != (tc.name == "all") {
					t.Error("incorrect final parameters")
				}
			}))
			defer up.Close()
			var body map[string]json.RawMessage
			json.Unmarshal([]byte(`{"model":"alias","messages":[],"max_tokens":32,"stream_options":{"include_usage":true},"reasoning_effort":"high"}`), &body)
			var entries []Attempt
			trace := Trace{Save: func(a Attempt) { entries = append(entries, a) }}
			res, _, err := Send(t.Context(), up.Client(), Request{Trace: &trace, BaseURL: up.URL, Model: "real", Endpoint: "/chat/completions", Body: body})
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != tc.status || int(calls.Load()) != tc.count || res.Header.Get(OmittedHeader) != tc.omitted || len(entries) != tc.count {
				t.Fatalf("status %d calls %d entries %d", res.StatusCode, calls.Load(), len(entries))
			}
			for i, a := range entries {
				if a.Number != i+1 || !strings.Contains(string(a.Client), "reasoning_effort") {
					t.Fatal("lost original trace")
				}
			}
		})
	}
}
