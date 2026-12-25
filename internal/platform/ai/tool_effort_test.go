package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

const requestedOnly = `{"error":{"code":null,"message":"On this model, function tools conflict with the requested 'reasoning_effort' in Chat Completions. For reasoning across tool turns, check whether /v1/responses supports your model and settings.","param":"reasoning_effort","type":"invalid_request_error"}}`
const samplingConflict = `{"error":{"code":null,"message":"On this model, function tools conflict with the default 'reasoning_effort' in Chat Completions. For reasoning across tool turns, check whether /v1/responses supports your model and settings. To use its sampling defaults, omit 'temperature'.","param":"reasoning_effort","type":"invalid_request_error"}}`
const toolConflict = `{"error":{"code":null,"message":"On this model, function tools conflict with the default 'reasoning_effort' in Chat Completions. To disable reasoning in Chat, set 'reasoning_effort' to 'none'. For reasoning across tool turns, check whether /v1/responses supports your model and settings.","param":"reasoning_effort","type":"invalid_request_error"}}`
const limitConflict = `{"error":{"code":"unsupported_parameter","message":"Unsupported parameter: 'max_tokens' is not supported with this model. Use 'max_completion_tokens' instead.","param":"max_tokens","type":"invalid_request_error"}}`
const unsupportedEffort = `{"error":{"param":"reasoning_effort","code":"unsupported_value"}}`

func TestFunctionToolReasoning(t *testing.T) {
	const chat = "/chat/completions"
	requestedConflict := strings.Replace(samplingConflict, "the default 'reasoning_effort'", "the requested 'reasoning_effort'", 1)
	for _, tc := range []struct {
		name, endpoint, effort string
		tools                  bool
		errors                 []string
		status, calls          int
	}{
		{"default direct", chat, "high", true, []string{requestedOnly}, 200, 2},
		{"default after low", chat, "minimal", true, []string{minimalRejected, requestedOnly}, 200, 3},
		{"default after sampling", chat, "minimal", true, []string{minimalRejected, requestedConflict, requestedOnly}, 200, 4},
		{"default after limit", chat, "minimal", true, []string{limitConflict, minimalRejected, requestedConflict, requestedOnly}, 200, 5},
		{"default final", chat, "minimal", true, []string{limitConflict, minimalRejected, requestedConflict, requestedOnly, toolConflict}, 400, 5},
		{"default rejected", chat, "low", true, []string{requestedOnly, requestedOnly}, 400, 2},
		{"default then none", chat, "low", true, []string{requestedOnly, toolConflict}, 400, 2},
		{"already default", chat, "", true, []string{requestedOnly}, 400, 1},
		{"not a tool request", chat, "high", false, []string{requestedOnly}, 400, 1},
		{"not chat", "/responses", "high", true, []string{requestedOnly}, 400, 1},
		{"sampling", chat, "", true, []string{samplingConflict}, 200, 2},
		{"requested after minimal", chat, "minimal", true, []string{minimalRejected, requestedConflict}, 200, 3},
		{"requested explicit", chat, "low", true, []string{requestedConflict}, 200, 2},
		{"sampling explicit", chat, "high", true, []string{samplingConflict}, 200, 2},
		{"sampling chain", chat, "minimal", true, []string{limitConflict, minimalRejected, samplingConflict}, 200, 4},
		{"sampling after none", chat, "", true, []string{toolConflict, samplingConflict}, 200, 3},
		{"sampling repeats", chat, "low", true, []string{samplingConflict, samplingConflict}, 400, 2},
		{"sampling no tools", chat, "high", false, []string{samplingConflict}, 400, 1},
		{"sampling responses", "/responses", "high", true, []string{samplingConflict}, 400, 1},
		{"sampling missing", chat, "high", true, []string{samplingConflict}, 400, 1},
		{"trae", chat, "", true, []string{limitConflict, toolConflict}, 200, 3},
		{"no effort", chat, "", true, []string{toolConflict}, 200, 2},
		{"explicit effort", chat, "high", true, []string{toolConflict}, 200, 2},
		{"after omit", chat, "high", true, []string{limitConflict, unsupportedEffort, toolConflict}, 200, 4},
		{"supported", chat, "high", true, nil, 200, 1},
		{"already none", chat, "none", true, []string{toolConflict}, 400, 1},
		{"no function", chat, "", false, []string{toolConflict}, 400, 1},
		{"no loop", chat, "", true, []string{toolConflict, unsupportedEffort}, 400, 2},
		{"repeat", chat, "", true, []string{toolConflict, toolConflict}, 400, 2},
		{"responses", "/responses", "", true, []string{toolConflict}, 400, 1},
		{"ambiguous", chat, "", true, []string{unsupportedEffort}, 400, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]json.RawMessage
			json.Unmarshal([]byte(`{"model":"local","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"hello"},{"role":"assistant","tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{}"}}]},{"role":"tool","tool_call_id":"call_1","content":"ok"}],"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],"tool_choice":"auto","max_tokens":512}`), &body)
			if tc.name != "sampling missing" {
				body["temperature"] = json.RawMessage("0")
				body["top_p"] = json.RawMessage("0.9")
			}
			if !tc.tools {
				delete(body, "tools")
			}
			if tc.effort != "" {
				body["reasoning_effort"], _ = json.Marshal(tc.effort)
			}
			orig, _ := json.Marshal(body)
			var calls atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				index := int(calls.Add(1)) - 1
				w.Header().Set(EffortHeader, "spoof")
				var got, want map[string]any
				json.Unmarshal(orig, &want)
				want["model"] = "real"
				for _, problem := range tc.errors[:min(index, len(tc.errors))] {
					switch problem {
					case limitConflict:
						want["max_completion_tokens"] = want["max_tokens"]
						delete(want, "max_tokens")
					case samplingConflict, requestedConflict:
						delete(want, "temperature")
					case minimalRejected:
						want["reasoning_effort"] = "low"
					case toolConflict:
						want["reasoning_effort"] = "none"
					case unsupportedEffort, requestedOnly:
						delete(want, "reasoning_effort")
					}
				}
				if json.NewDecoder(r.Body).Decode(&got) != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("attempt %d changed request unexpectedly", index+1)
				}
				if index < len(tc.errors) {
					w.WriteHeader(400)
					io.WriteString(w, tc.errors[index])
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: [DONE]\n\n")
			}))
			defer up.Close()
			res, reason, err := Send(t.Context(), up.Client(), Request{BaseURL: up.URL, Endpoint: tc.endpoint, Model: "real", Body: body})
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if int(calls.Load()) != tc.calls || res.StatusCode != tc.status {
				t.Fatalf("got HTTP %d after %d calls", res.StatusCode, calls.Load())
			}
			wantOmitted := ""
			if tc.calls > 1 && (slices.Contains(tc.errors, samplingConflict) || slices.Contains(tc.errors, requestedConflict)) {
				wantOmitted = "temperature"
			}
			if (tc.name == "sampling missing" || tc.name == "sampling repeats") && !strings.Contains(reason.Hint, "temperature") {
				t.Fatal("missing sampling diagnostic")
			}
			usedDefault := slices.Contains(tc.errors[:tc.calls-1], requestedOnly)
			if usedDefault {
				if wantOmitted != "" {
					wantOmitted += ", "
				}
				wantOmitted += "reasoning_effort"
				if tc.status == 400 && !strings.Contains(reason.Hint, "默认") {
					t.Error("missing default diagnostic")
				}
			}
			if res.Header.Get(OmittedHeader) != wantOmitted {
				t.Fatal("stale omission header")
			}
			wantHeader := ""
			if slices.Contains(tc.errors, minimalRejected) {
				wantHeader = "low"
			}
			if tc.endpoint == chat && tc.tools && tc.effort != "none" && slices.Contains(tc.errors, toolConflict) {
				wantHeader = "none"
			}
			if usedDefault {
				wantHeader = ""
			}
			if res.Header.Get(EffortHeader) != wantHeader {
				t.Fatal("incorrect effort header")
			}
			if tc.status == 200 {
				got, _ := io.ReadAll(res.Body)
				if string(got) != "data: [DONE]\n\n" {
					t.Error("stream changed")
				}
			}
		})
	}
}
