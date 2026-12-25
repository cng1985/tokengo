package ai

import "encoding/json"

const ProtocolHeader = "X-TokenGo-Upstream-Protocol"

type fields = map[string]json.RawMessage

func encode(v any) json.RawMessage   { b, _ := json.Marshal(v); return b }
func str(raw json.RawMessage) string { var s string; _ = json.Unmarshal(raw, &s); return s }

// Only convert Chat fields with a known equivalent. Never silently discard
// a constraint or enable hosted tools or response storage on fallback.
func responsesBody(src fields) fields {
	dst := fields{"store": encode(false)}
	for k, v := range src {
		switch k {
		case "model", "stream", "parallel_tool_calls", "temperature", "top_p", "user", "metadata", "service_tier", "safety_identifier", "prompt_cache_key", "store":
			dst[k] = v
		case "max_tokens", "max_completion_tokens":
			if dst["max_output_tokens"] != nil {
				return nil
			}
			dst["max_output_tokens"] = v
		case "tools":
			var tools []fields
			if json.Unmarshal(v, &tools) != nil || len(tools) == 0 {
				return nil
			}
			for i, t := range tools {
				raw := convertFunction(encode(t), false, false)
				var f fields
				if json.Unmarshal(raw, &f) != nil {
					return nil
				}
				// Responses otherwise normalizes omitted strict to a strict schema.
				if f["strict"] == nil {
					f["strict"] = encode(false)
				}
				tools[i] = f
			}
			dst[k] = encode(tools)
		case "tool_choice":
			switch str(v) {
			case "auto", "required", "none":
				dst[k] = v
			default:
				dst[k] = convertFunction(v, false, true)
				if dst[k] == nil {
					return nil
				}
			}
		case "messages":
			var msgs []fields
			if json.Unmarshal(v, &msgs) != nil || len(msgs) == 0 {
				return nil
			}
			input := responseInput(msgs)
			if len(input) == 0 {
				return nil
			}
			dst["input"] = encode(input)
		case "stream_options":
			var opts fields
			if json.Unmarshal(v, &opts) != nil {
				return nil
			}
			delete(opts, "include_usage")
			if len(opts) != 0 {
				return nil
			}
		case "n":
			if string(v) != "1" {
				return nil
			}
		case "stop":
			if string(v) != "null" && string(v) != "[]" {
				return nil
			}
		case "frequency_penalty", "presence_penalty":
			var p float64
			if json.Unmarshal(v, &p) != nil || p != 0 {
				return nil
			}
		case "logprobs":
			if string(v) != "false" {
				return nil
			}
		default:
			return nil
		}
	}
	if dst["input"] == nil || dst["tools"] == nil {
		return nil
	}
	return dst
}

func responseInput(msgs []fields) []fields {
	var input []fields
	for _, m := range msgs {
		role := str(m["role"])
		content := m["content"]
		for k, v := range m {
			if k != "role" && k != "content" && !(role == "tool" && k == "tool_call_id") && !(role == "assistant" && k == "tool_calls") && string(v) != "null" {
				return nil
			}
		}
		switch role {
		case "tool":
			if str(m["tool_call_id"]) == "" || len(content) == 0 || content[0] != '"' {
				return nil
			}
			input = append(input, fields{"type": encode("function_call_output"), "call_id": m["tool_call_id"], "output": content})
			continue
		case "user", "assistant", "system", "developer":
		default:
			return nil
		}
		var calls []fields
		if m["tool_calls"] != nil && json.Unmarshal(m["tool_calls"], &calls) != nil {
			return nil
		}
		if len(content) > 0 && string(content) != "null" {
			if content[0] != '"' {
				var parts []fields
				if json.Unmarshal(content, &parts) != nil || len(parts) == 0 {
					return nil
				}
				for i, part := range parts {
					switch str(part["type"]) {
					case "text":
						part["type"] = encode("input_text")
					case "image_url":
						var img fields
						if role != "user" || len(part) != 2 || json.Unmarshal(part["image_url"], &img) != nil || str(img["url"]) == "" {
							return nil
						}
						img["type"] = encode("input_image")
						img["image_url"] = img["url"]
						delete(img, "url")
						parts[i] = img
					default:
						return nil
					}
				}
				content = encode(parts)
			}
			input = append(input, fields{"role": m["role"], "content": content})
		} else if len(calls) == 0 {
			return nil
		}
		for _, call := range calls {
			var f fields
			if str(call["type"]) != "function" || str(call["id"]) == "" || json.Unmarshal(call["function"], &f) != nil || str(f["name"]) == "" || str(f["arguments"]) == "" {
				return nil
			}
			input = append(input, fields{"type": encode("function_call"), "call_id": call["id"], "name": f["name"], "arguments": f["arguments"]})
		}
	}
	return input
}
