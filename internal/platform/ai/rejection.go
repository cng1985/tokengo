package ai

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// Rejection contains only local messages and known protocol field names.
// Upstream messages may quote credentials, tool arguments or prompt text.
type Rejection struct {
	Code, Param, Hint       string
	replacement             string
	tryLow, defaultConflict bool
}

type problem struct {
	Code    string
	Param   string
	Message string
}

var lowValue = regexp.MustCompile(`\blow\b`)

// Distinguish an unsupported effort value from an unsupported field.
func rejectsMinimal(code, msg string) bool {
	if code == "unsupported_parameter" || code == "unknown_parameter" {
		return false
	}
	rejected, supported, listed := strings.Cut(msg, "supported values are")
	if listed && !lowValue.MatchString(supported) {
		return false
	}
	return code == "unsupported_value" || strings.HasPrefix(rejected, "unsupported value: 'reasoning_effort' does not support 'minimal'") ||
		strings.HasPrefix(rejected, "'reasoning_effort' does not support 'minimal'")
}

const disableReasoning = "disable_reasoning"
const omitTemperature = "omit_temperature"
const defaultToolEffort = "default_tool_effort"

// Match the rejected field at the start, not incidental mentions inside
// a prompt, tool error, or an explanation about a different parameter.
const effortName = `['"]?reasoning_effort['"]?`

var effortRejection = regexp.MustCompile(`^(?:` +
	`(?:unsupported (?:parameter|value):|invalid value for|unrecognized request argument supplied:) +` + effortName +
	`|(?:(?:the )?(?:parameter|field) +)?` + effortName + ` +(?:is (?:not supported|unsupported|invalid|not allowed)|does not support|must be one of)` +
	`|(?:this model|the model) does not support (?:the parameter )?` + effortName +
	`)(?:[ .:,]|$)`)

func describe(r io.Reader) Rejection {
	var payload struct {
		Error   problem
		Code    string
		Message string
	}
	fallback := Rejection{Code: "invalid_request_error", Hint: "上游拒绝请求，请与控制台对应接口的测试对比，检查额外参数、消息格式和工具调用"}
	data, err := io.ReadAll(io.LimitReader(r, 32<<10))
	if err != nil || json.Unmarshal(data, &payload) != nil {
		return fallback
	}
	p := payload.Error
	if p.Message == "" && p.Code == "" && p.Param == "" {
		p = problem{Code: payload.Code, Message: payload.Message}
	}
	msg := strings.TrimSpace(strings.ToLower(strings.ReplaceAll(p.Message, "`", "'")))
	code := strings.ToLower(p.Code)
	switch {
	case code == "context_length_exceeded" || strings.Contains(msg, "maximum context length") || strings.Contains(msg, "context length exceeded"):
		return Rejection{Code: "context_length_exceeded", Hint: "超出模型上下文长度，请缩短对话、工具描述或输出上限"}
	case code == "model_not_found" || strings.Contains(msg, "model does not exist"):
		return Rejection{Code: "model_not_found", Param: "model", Hint: "请核对上游模型名和模型访问权限"}
	case code == "content_filter" || code == "data_inspection_failed" || code == "content_policy_violation":
		return Rejection{Code: "content_filter", Hint: "请求未通过上游内容检查"}
	}
	switch code {
	case "unsupported_parameter", "unsupported_value", "invalid_value", "invalid_type", "missing_required_parameter", "unknown_parameter":
		fallback.Code = code
	}
	// Only report recognized field names, never values or arbitrary error text.
	param := strings.TrimSpace(strings.ToLower(p.Param))
	if param == "stream_options.include_usage" || param == "include_usage" ||
		(param == "" && (strings.Contains(msg, "'stream_options.include_usage'") || strings.Contains(msg, `"stream_options.include_usage"`))) {
		param = "stream_options"
	}
	if param == "" && effortRejection.MatchString(msg) {
		param = "reasoning_effort"
	}
	if param == "" {
		for _, name := range []string{"max_completion_tokens", "max_output_tokens", "max_tokens", "stream_options", "temperature", "top_p", "reasoning_effort", "response_format", "tool_choice", "tools", "messages"} {
			if strings.Contains(msg, "'"+name+"'") || strings.Contains(msg, "\""+name+"\"") || strings.HasPrefix(msg, name+" ") {
				param = name
				break
			}
		}
	}
	switch param {
	case "max_tokens", "max_completion_tokens", "max_output_tokens":
		fallback.Hint = "请检查输出 Token 上限和当前接口支持的参数名"
		if code == "unsupported_parameter" || strings.Contains(msg, "unsupported parameter") || strings.Contains(msg, "not supported") {
			for _, to := range []string{"max_completion_tokens", "max_tokens"} {
				if to != param && (strings.Contains(msg, "use '"+to+"' instead") || strings.Contains(msg, "use \""+to+"\" instead") || strings.Contains(msg, "use "+to+" instead")) {
					fallback.replacement = to
					fallback.Hint = "上游要求使用 " + to + "，请勿同时提交多个输出上限"
				}
			}
		}
	case "stream_options":
		fallback.Hint = "请仅在 stream=true 且模型支持时发送流式选项"
		if strings.Contains(msg, "only") && strings.Contains(msg, "stream") && strings.Contains(msg, "true") {
			fallback.replacement = "omit"
		}
	case "reasoning_effort":
		fallback.Hint = "请在第三方高级设置中取消此参数，使用模型默认值"
		// A mention in free-form text alone can be quoted client input.
		switch code {
		case "", "invalid_request_error", "unsupported_parameter", "unsupported_value", "invalid_value", "invalid_type", "unknown_parameter", "invalid_enum_value", "invalid_parameter", "invalid_parameter_value":
			normalized := strings.ReplaceAll(msg, `"`, "'")
			normalized = strings.TrimPrefix(normalized, "on this model, ")
			toolConflict := strings.HasPrefix(normalized, "function tools conflict with the default 'reasoning_effort'") ||
				strings.HasPrefix(normalized, "function tools conflict with the requested 'reasoning_effort'")
			if toolConflict && strings.Contains(normalized, "sampling defaults, omit 'temperature'") {
				// The upstream reports reasoning_effort but asks to change sampling.
				fallback.replacement = omitTemperature
				fallback.Hint = "上游要求省略 temperature 并使用模型默认采样参数"
			} else if toolConflict && strings.Contains(normalized, "set 'reasoning_effort' to 'none'") {
				fallback.replacement = disableReasoning
				fallback.Hint = "上游要求函数工具调用使用 reasoning_effort=none，请核对模型的工具支持"
			} else if toolConflict {
				fallback.defaultConflict = strings.HasPrefix(normalized, "function tools conflict with the default ") && p.Param == "reasoning_effort"
				fallback.replacement = defaultToolEffort
				fallback.Hint = "Chat 函数工具与推理强度冲突，请使用模型默认值"
			} else if strings.EqualFold(strings.TrimSpace(p.Param), param) || effortRejection.MatchString(msg) {
				fallback.tryLow = rejectsMinimal(code, normalized)
				fallback.replacement = "omit"
			}
		}
	case "temperature", "top_p", "frequency_penalty", "presence_penalty", "logprobs", "top_logprobs", "stop", "seed", "n", "reasoning", "thinking", "parallel_tool_calls", "verbosity", "store", "stream", "metadata", "service_tier":
		fallback.Hint = "请在第三方高级设置中取消此参数，使用模型默认值"
	case "tools", "tool_choice", "functions", "function_call":
		fallback.Hint = "请检查工具定义和模型的工具调用能力，或关闭工具后重试"
	case "response_format", "text":
		fallback.Hint = "请检查结构化输出格式，或先改用普通文本"
	case "model":
		fallback.Hint = "请检查上游模型是否支持当前接口"
	case "input", "instructions", "dimensions", "encoding_format":
		fallback.Hint = "请核对当前接口的输入类型与参数格式"
	default:
		if param == "messages" || strings.HasPrefix(param, "messages[") || strings.HasPrefix(param, "messages.") {
			param = "messages"
			fallback.Hint = "请检查消息角色、内容类型及工具调用的上下文"
		} else if strings.HasPrefix(param, "tools[") || strings.HasPrefix(param, "tools.") {
			param = "tools"
			fallback.Hint = "请检查工具定义与 JSON Schema"
		} else {
			return fallback
		}
	}
	fallback.Param = param
	return fallback
}

// Apply only the specific compatibility adjustment selected by describe.
func (p Rejection) repair(body map[string]json.RawMessage) bool {
	value, ok := body[p.Param]
	// Omitting effort can itself select a default incompatible with tools.
	if p.replacement == disableReasoning {
		var effort string
		if json.Unmarshal(value, &effort) == nil && effort == "none" {
			return false
		}
		if !hasFunctionTool(body["tools"]) {
			return false
		}
		body[p.Param] = json.RawMessage(`"none"`)
		return true
	}
	if !ok {
		return false
	}
	switch p.replacement {
	case "omit":
		if p.Param == "stream_options" {
			if v, exists := body["stream"]; exists && !bytes.Equal(bytes.TrimSpace(v), []byte("false")) {
				return false
			}
		}
	case "max_tokens", "max_completion_tokens":
		if _, exists := body[p.replacement]; exists {
			return false
		}
		var limit int64
		if json.Unmarshal(value, &limit) != nil || limit <= 0 {
			return false
		}
		body[p.replacement] = value
	default:
		return false
	}
	delete(body, p.Param)
	return true
}

func hasFunctionTool(raw json.RawMessage) bool {
	var tools []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &tools) != nil {
		return false
	}
	for _, tool := range tools {
		if tool.Type == "function" {
			return true
		}
	}
	return false
}
