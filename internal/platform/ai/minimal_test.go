package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const minimalRejected = `{"error":{"code":"unsupported_value","message":"Unsupported value: 'reasoning_effort' does not support 'minimal' with this model. Supported values are: 'low', 'medium', 'high', and 'xhigh'.","param":"reasoning_effort","type":"invalid_request_error"}}`

func TestMinimalEffort(t *testing.T) {
	for _, tc := range []struct {
		name, endpoint string
		errors         []string
		want           []string
		status         int
		header         string
	}{
		{"native", "/chat/completions", nil, []string{"minimal"}, 200, ""},
		{"unsupported", "/chat/completions", []string{minimalRejected}, []string{"minimal", "low"}, 200, "low"},
		{"structured", "/chat/completions", []string{unsupportedEffort}, []string{"minimal", "low"}, 200, "low"},
		{"limit first", "/chat/completions", []string{limitConflict, minimalRejected}, []string{"minimal", "minimal", "low"}, 200, "low"},
		{"limit later", "/chat/completions", []string{minimalRejected, limitConflict}, []string{"minimal", "low", "low"}, 200, "low"},
		{"no loop", "/chat/completions", []string{minimalRejected, minimalRejected}, []string{"minimal", "low"}, 400, "low"},
		{"low excluded", "/chat/completions", []string{strings.Replace(minimalRejected, "'low', ", "", 1)}, []string{"minimal", ""}, 200, ""},
		{"unsupported field", "/chat/completions", []string{`{"error":{"param":"reasoning_effort","code":"unsupported_parameter"}}`}, []string{"minimal", ""}, 200, ""},
		{"tool conflict", "/chat/completions", []string{minimalRejected, toolConflict}, []string{"minimal", "low", "none"}, 200, "none"},
		{"other endpoint", "/responses", []string{minimalRejected}, []string{"minimal"}, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]json.RawMessage
			if err := json.Unmarshal([]byte(`{"model":"local","messages":[{"role":"user","content":"test"}],"stream":true,"reasoning_effort":"minimal","max_tokens":64,"tools":[{"type":"function","function":{"name":"lookup"}}]}`), &body); err != nil {
				t.Fatal(err)
			}
			var attempts []Attempt
			trace := Trace{Save: func(a Attempt) { attempts = append(attempts, a) }}
			var index atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.Copy(io.Discard, r.Body)
				n := int(index.Add(1)) - 1
				if n < len(tc.errors) {
					w.WriteHeader(400)
					io.WriteString(w, tc.errors[n])
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: [DONE]\n\n")
			}))
			defer up.Close()
			res, _, err := Send(t.Context(), up.Client(), Request{BaseURL: up.URL, Model: "upstream", Endpoint: tc.endpoint, Body: body, Trace: &trace})
			if err != nil {
				t.Fatal(err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
			var got []string
			for _, a := range attempts {
				var req struct {
					Effort string `json:"reasoning_effort"`
				}
				if json.Unmarshal(a.Request, &req) != nil || !strings.Contains(string(a.Client), `"reasoning_effort":"minimal"`) {
					t.Fatal("invalid trace")
				}
				got = append(got, req.Effort)
			}
			if !slices.Equal(got, tc.want) || res.StatusCode != tc.status || res.Header.Get(EffortHeader) != tc.header || tc.header != "" && res.Header.Get(OmittedHeader) != "" {
				t.Fatalf("efforts %q status %d header %q", got, res.StatusCode, res.Header.Get(EffortHeader))
			}
		})
	}
}
