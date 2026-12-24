package ai

import "encoding/json"

// Chat nests the function definition. Responses puts its fields next to type.
// Only convert unambiguous standard shapes. Leave vendor extensions untouched.
func adaptFunctionTools(endpoint string, body map[string]json.RawMessage) {
	if endpoint != "/chat/completions" && endpoint != "/responses" {
		return
	}
	chat := endpoint == "/chat/completions"
	// Do not partially translate a request whose message envelope belongs
	// to the other endpoint. The upstream should diagnose it unchanged.
	if (!chat && body["messages"] != nil) || (chat && body["input"] != nil) {
		return
	}
	if raw := body["tools"]; raw != nil {
		var tools []json.RawMessage
		if json.Unmarshal(raw, &tools) == nil {
			changed := false
			for i, tool := range tools {
				if converted := convertFunction(tool, chat, false); converted != nil {
					tools[i] = converted
					changed = true
				}
			}
			if changed {
				body["tools"], _ = json.Marshal(tools)
			}
		}
	}
	if choice := body["tool_choice"]; choice != nil {
		if converted := convertFunction(choice, chat, true); converted != nil {
			body["tool_choice"] = converted
		}
	}
}

func convertFunction(raw json.RawMessage, chat, choice bool) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || string(obj["type"]) != `"function"` {
		return nil
	}
	definition := obj
	if chat {
		if obj["function"] != nil {
			return nil
		}
		delete(definition, "type")
	} else {
		if len(obj) != 2 || obj["function"] == nil {
			return nil
		}
		definition = nil
		if json.Unmarshal(obj["function"], &definition) != nil {
			return nil
		}
	}
	var name string
	if json.Unmarshal(definition["name"], &name) != nil || name == "" {
		return nil
	}
	for field := range definition {
		if field != "name" && (choice || (field != "description" && field != "parameters" && field != "strict")) {
			return nil
		}
	}
	if chat {
		obj = map[string]json.RawMessage{"type": json.RawMessage(`"function"`)}
		obj["function"], _ = json.Marshal(definition)
	} else {
		obj = definition
		obj["type"] = json.RawMessage(`"function"`)
	}
	result, _ := json.Marshal(obj)
	return result
}
