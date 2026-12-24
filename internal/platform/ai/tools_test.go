package ai

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAdaptFunctionTools(t *testing.T) {
	const flat = `{"tools":[{"type":"function","name":"check","description":"test","parameters":{"type":"object","properties":{"id":{"type":"integer","minimum":9007199254740993}}},"strict":false},{"type":"web_search"}],"tool_choice":{"type":"function","name":"check"},"parallel_tool_calls":true}`
	const nested = `{"tools":[{"type":"function","function":{"name":"check","description":"test","parameters":{"type":"object","properties":{"id":{"type":"integer","minimum":9007199254740993}}},"strict":false}},{"type":"web_search"}],"tool_choice":{"type":"function","function":{"name":"check"}},"parallel_tool_calls":true}`
	const extended = `{"tools":[{"type":"function","name":"custom","extension":true},{"type":"function","function":{"name":"f"},"name":"ambiguous"},{"type":"function","function":{"name":"f","extra":1}}],"tool_choice":"required","functions":[{"name":"old"}]}`
	for _, tt := range []struct{ path, in, want string }{
		{"/chat/completions", flat, nested}, {"/responses", nested, flat}, {"/responses", flat, flat}, {"/chat/completions", nested, nested}, {"/responses", extended, extended}, {"/chat/completions", extended, extended}, {"/assistants", flat, flat},
	} {
		var body map[string]json.RawMessage
		if err := json.Unmarshal([]byte(tt.in), &body); err != nil {
			t.Fatal(err)
		}
		adaptFunctionTools(tt.path, body)
		got, _ := json.Marshal(body)
		var wantBody map[string]any
		var actual map[string]any
		if json.Unmarshal(got, &actual) != nil || json.Unmarshal([]byte(tt.want), &wantBody) != nil || !reflect.DeepEqual(actual, wantBody) {
			t.Fatalf("%s: %s", tt.path, got)
		}
		if tt.in != extended && !strings.Contains(string(got), "9007199254740993") {
			t.Fatal("lost precision")
		}
	}
}
