package ai

import "encoding/json"

// Keep the original options bytes intact for tracing and compatibility retries.
func requestStreamUsage(endpoint string, body map[string]json.RawMessage) bool {
	if (endpoint != "/chat/completions" && endpoint != "/completions") || string(body["stream"]) != "true" {
		return false
	}
	var opts map[string]json.RawMessage
	if raw := body["stream_options"]; raw != nil && json.Unmarshal(raw, &opts) != nil {
		return false
	}
	if opts == nil {
		opts = make(map[string]json.RawMessage)
	}
	switch string(opts["include_usage"]) {
	case "", "false", "null":
		opts["include_usage"] = json.RawMessage("true")
		body["stream_options"], _ = json.Marshal(opts)
		return true
	}
	return false
}
