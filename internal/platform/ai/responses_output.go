package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type object = map[string]any
type outputItem struct {
	Type, Name, Arguments string
	CallID                string `json:"call_id"`
	Content               []struct{ Type, Text, Refusal string }
}
type responseResult struct {
	ID, Model, Status string
	Created           int64 `json:"created_at"`
	Output            []outputItem
	Usage             fields
	Incomplete        struct{ Reason string } `json:"incomplete_details"`
}

var badResponse = errors.New("invalid upstream Responses output")

const outputLimit = 16 << 20

func (r responseResult) usage() fields {
	if len(r.Usage) == 0 {
		return nil
	}
	dst := fields{}
	for k, v := range r.Usage {
		switch k {
		case "input_tokens", "input_tokens_details":
			k = strings.Replace(k, "input", "prompt", 1)
		case "output_tokens", "output_tokens_details":
			k = strings.Replace(k, "output", "completion", 1)
		}
		dst[k] = v
	}
	return dst
}
func (r responseResult) envelope(chunk bool, choices []object) object {
	kind := "chat.completion"
	if chunk {
		kind += ".chunk"
	}
	return object{"id": "chatcmpl-" + r.ID, "created": r.Created, "object": kind, "model": r.Model, "choices": choices}
}
func (r responseResult) finish(tools bool) string {
	switch r.Status {
	case "completed":
		if tools {
			return "tool_calls"
		}
		return "stop"
	case "incomplete":
		if r.Incomplete.Reason == "content_filter" {
			return "content_filter"
		}
		return "length"
	}
	return ""
}
func (o outputItem) call() object {
	return object{"type": "function", "id": o.CallID, "function": object{"name": o.Name, "arguments": o.Arguments}}
}

func (r responseResult) chat() (object, error) {
	var text, refusal strings.Builder
	var calls []object
	for _, item := range r.Output {
		switch item.Type {
		case "function_call":
			if item.CallID == "" || item.Name == "" {
				return nil, badResponse
			}
			calls = append(calls, item.call())
		case "message":
			for _, part := range item.Content {
				switch part.Type {
				case "output_text":
					text.WriteString(part.Text)
				case "refusal":
					refusal.WriteString(part.Refusal)
				default:
					return nil, badResponse
				}
			}
		case "reasoning":
		default:
			return nil, badResponse
		}
	}
	finish := r.finish(len(calls) > 0)
	msg := object{"role": "assistant", "content": nil}
	if text.Len() > 0 {
		msg["content"] = text.String()
	}
	if refusal.Len() > 0 {
		msg["refusal"] = refusal.String()
	}
	if len(calls) > 0 {
		msg["tool_calls"] = calls
	}
	if finish == "" || (len(msg) == 2 && text.Len() == 0 && finish == "stop") {
		return nil, badResponse
	}
	out := r.envelope(false, []object{{"index": 0, "message": msg, "finish_reason": finish}})
	if usage := r.usage(); usage != nil {
		out["usage"] = usage
	}
	return out, nil
}

func convertResponse(res *http.Response, model string, stream bool) (*http.Response, Rejection, error) {
	res.ContentLength = -1
	res.Header.Del("Content-Length")
	res.Header.Del("ETag")
	if stream && strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		res.Body = bridgeStream(res.Body, model)
		return res, Rejection{}, nil
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, outputLimit+1))
	var r responseResult
	if err != nil || len(raw) > outputLimit || json.Unmarshal(raw, &r) != nil || stream {
		return nil, Rejection{}, badResponse
	}
	if r.Model == "" {
		r.Model = model
	}
	out, err := r.chat()
	if err != nil {
		return nil, Rejection{}, err
	}
	res.Body = io.NopCloser(bytes.NewReader(encode(out)))
	res.Header.Set("Content-Type", "application/json")
	return res, Rejection{}, nil
}
