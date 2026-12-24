package gateway

import (
	"encoding/json"
	"strings"
)

func toolProbe(mode string, body map[string]json.RawMessage) string {
	body["tools"] = json.RawMessage(`[{"type":"function","name":"tokengo_probe","description":"Confirm connectivity","parameters":{"type":"object","properties":{"value":{"type":"string","enum":["OK"]}},"required":["value"],"additionalProperties":false}}]`)
	body["tool_choice"] = json.RawMessage(`{"type":"function","name":"tokengo_probe"}`)
	if mode == "responses_tools" {
		body["input"] = json.RawMessage(`"Call tokengo_probe with value OK."`)
		body["store"] = json.RawMessage("false")
		return "/responses"
	}
	body["messages"] = json.RawMessage(`[{"role":"user","content":"Call tokengo_probe with value OK."}]`)
	return "/chat/completions"
}

func validToolProbe(endpoint string, raw []byte) bool {
	type function struct{ Name, Arguments string }
	var result struct {
		Choices []struct {
			Message struct {
				Calls []struct {
					ID, Type string
					Function function
				} `json:"tool_calls"`
			}
		}
		Status string
		Output []struct {
			Type   string
			CallID string `json:"call_id"`
			function
		}
	}
	if json.Unmarshal(raw, &result) != nil {
		return false
	}
	valid := func(id string, fn function) bool {
		var args map[string]string
		return strings.TrimSpace(id) != "" && fn.Name == "tokengo_probe" && json.Unmarshal([]byte(fn.Arguments), &args) == nil && len(args) == 1 && args["value"] == "OK"
	}
	switch endpoint {
	case "/chat/completions":
		if len(result.Choices) == 0 {
			return false
		}
		for _, call := range result.Choices[0].Message.Calls {
			if call.Type == "function" && valid(call.ID, call.Function) {
				return true
			}
		}
	case "/responses":
		if result.Status != "completed" {
			return false
		}
		for _, item := range result.Output {
			if item.Type == "function_call" && valid(item.CallID, item.function) {
				return true
			}
		}
	}
	return false
}
