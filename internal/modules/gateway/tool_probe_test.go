package gateway

import (
	"strings"
	"testing"
)

func TestToolProbe(t *testing.T) {
	for path, good := range map[string]string{
		"/chat/completions": `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"tokengo_probe","arguments":"{\"value\":\"OK\"}"}}]}}]}`,
		"/responses":        `{"status":"completed","output":[{"type":"reasoning"},{"type":"function_call","call_id":"call_1","name":"tokengo_probe","arguments":"{\"value\":\"OK\"}"}]}`,
	} {
		if !validToolProbe(path, []byte(good)) {
			t.Fatal(path)
		}
		for _, bad := range []string{strings.ReplaceAll(good, "OK", "bad"), strings.ReplaceAll(good, "call_1", ""), strings.ReplaceAll(good, "tokengo_probe", "wrong"), `{"choices":[{"message":{"content":"OK"}}]}`, `{"status":"completed","output":[]}`} {
			if validToolProbe(path, []byte(bad)) {
				t.Fatal("invalid probe accepted", bad)
			}
		}
	}
}
