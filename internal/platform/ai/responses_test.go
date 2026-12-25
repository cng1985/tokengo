package ai

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestResponsesHistory(t *testing.T) {
	var src fields
	err := json.Unmarshal([]byte(`{"model":"gpt","tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],"tool_choice":{"type":"function","function":{"name":"lookup"}},"messages":[{"role":"system","content":"rules"},{"role":"user","content":[{"type":"text","text":"hello"},{"type":"image_url","image_url":{"url":"https://example.org/test","detail":"low"}}]},{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"lookup","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c1","content":"result"}],"max_completion_tokens":150,"stream":true,"stream_options":{"include_usage":true}}`), &src)
	if err != nil {
		t.Fatal(err)
	}
	dst := responsesBody(src)
	var input []fields
	if json.Unmarshal(dst["input"], &input) != nil || len(input) != 4 || str(input[2]["call_id"]) != "c1" || str(input[3]["output"]) != "result" || !strings.Contains(string(input[1]["content"]), "input_image") {
		t.Fatal(string(encode(dst)))
	}
	if string(dst["max_output_tokens"]) != "150" || string(dst["store"]) != "false" || dst["stream_options"] != nil || string(dst["tool_choice"]) != `{"name":"lookup","type":"function"}` || !strings.Contains(string(dst["tools"]), `"strict":false`) {
		t.Fatal(string(encode(dst)))
	}
	for key, value := range map[string]string{"n": "2", "stop": `["END"]`, "tools": `[{"type":"web_search"}]`, "messages": `[{"role":"tool","content":"missing id"}]`, "stream_options": `{"unknown":true}`, "max_tokens": "20"} {
		saved := src[key]
		src[key] = json.RawMessage(value)
		if responsesBody(src) != nil {
			t.Fatal("converted unsupported field", key)
		}
		if saved == nil {
			delete(src, key)
		} else {
			src[key] = saved
		}
	}
}

func TestResponsesStream(t *testing.T) {
	raw := `event: response.created
data: {"type":"response.created","response":{"id":"resp_1","created_at":5}}

data: {"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning"}}
data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","call_id":"c1","name":"first","arguments":""}}
data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"{"}
data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"}"}
data: {"type":"response.function_call_arguments.done","output_index":1,"arguments":"{}"}
data: {"type":"response.output_item.done","output_index":2,"item":{"type":"function_call","call_id":"c2","name":"second","arguments":"{}"}}
data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning"},{"type":"function_call","call_id":"c1","name":"first","arguments":"{}"},{"type":"function_call","call_id":"c2","name":"second","arguments":"{}"}],"usage":{"input_tokens":5,"output_tokens":7,"total_tokens":12}}}
`
	body := bridgeStream(io.NopCloser(strings.NewReader(raw)), "model")
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	var arguments [2]string
	for l := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(l, "data: {") {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Calls []struct {
						Index    int
						Function struct{ Arguments string }
					} `json:"tool_calls"`
				}
			}
		}
		if err := json.Unmarshal([]byte(l[6:]), &chunk); err != nil {
			t.Fatal(err)
		}
		for _, choice := range chunk.Choices {
			for _, call := range choice.Delta.Calls {
				arguments[call.Index] += call.Function.Arguments
			}
		}
	}
	if arguments != [2]string{"{}", "{}"} || !strings.Contains(string(data), `"finish_reason":"tool_calls"`) || !strings.Contains(string(data), `"completion_tokens":7`) || strings.Count(string(data), "[DONE]") != 1 {
		t.Fatal(string(data))
	}
}
func TestResponsesFailure(t *testing.T) {
	for _, raw := range []string{"", `data: {"type":"response.failed","response":{"error":{"message":"private"}}}`, `data: {"type":"response.output_text.delta","delta":"partial"}`, `data: {"type":"response.function_call_arguments.delta","delta":"{}"}`} {
		body := bridgeStream(io.NopCloser(strings.NewReader(raw)), "model")
		data, err := io.ReadAll(body)
		body.Close()
		if err == nil || strings.Contains(string(data), "[DONE]") || strings.Contains(string(data), "private") {
			t.Fatal(string(data))
		}
	}
}

func TestDefaultConflictOnly(t *testing.T) {
	conflict := strings.Replace(requestedOnly, "the requested", "the default", 1)
	for body, want := range map[string]bool{
		conflict:         true,
		requestedOnly:    false,
		toolConflict:     false,
		samplingConflict: false,
		strings.Replace(conflict, `"param":"reasoning_effort"`, `"param":"temperature"`, 1): false,
		strings.Replace(conflict, "On this model", "User says: On this model", 1):           false,
	} {
		if describe(strings.NewReader(body)).defaultConflict != want {
			t.Fatal(body)
		}
	}
}

func TestResponsesFinish(t *testing.T) {
	for _, tc := range []struct{ status, reason, want string }{
		{"completed", "", "stop"}, {"incomplete", "max_output_tokens", "length"}, {"incomplete", "content_filter", "content_filter"}, {"failed", "", ""},
	} {
		var r responseResult
		json.Unmarshal([]byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"result"}]}]}`), &r)
		r.Status = tc.status
		r.Incomplete.Reason = tc.reason
		reply, e := r.chat()
		if (e != nil) != (tc.want == "") || tc.want != "" && !strings.Contains(string(encode(reply)), `"finish_reason":"`+tc.want+`"`) {
			t.Fatal(tc, reply)
		}
	}
}
