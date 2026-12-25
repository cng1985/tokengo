// Package ai implements the outbound OpenAI-compatible protocol.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Request struct {
	CheckResponses           func(context.Context) bool
	Trace, PersonalTrace     *Trace
	Endpoint, BaseURL, Model string
	Method, Query            string
	Headers                  http.Header
	Form                     *multipart.Form
	Raw                      []byte
	Key                      []byte
	Body                     map[string]json.RawMessage
}

const EffortHeader = "X-TokenGo-Reasoning-Effort"
const OmittedHeader = "X-TokenGo-Omitted-Parameter"

func Send(ctx context.Context, client *http.Client, x Request) (*http.Response, Rejection, error) {
	// Each window applies its own content policy, even when both are active.
	traces := [2]*Trace{x.Trace, x.PersonalTrace}
	var original [2]json.RawMessage
	var capture int
	for i, t := range traces {
		if t != nil {
			original[i] = t.parameters(x, true)
			capture = max(capture, t.limit())
		}
	}
	adaptFunctionTools(x.Endpoint, x.Body)
	originalOptions := x.Body["stream_options"]
	autoUsage := requestStreamUsage(x.Endpoint, x.Body)
	// An upstream may validate one field per 400. Both token-limit names
	// share a single correction to prevent oscillation between names.
	var omitted []string
	var renamedLimit, usedToolDefault, bridged bool
	var adjustedEffort string
	for attempt := 0; ; attempt++ {
		var start time.Time
		if capture > 0 {
			start = time.Now()
		}
		res, err := sendOnce(ctx, client, x)
		for i, t := range traces {
			if t != nil {
				t.observe(x, original[i], attempt+1, start, res)
			}
		}
		if err != nil {
			return res, Rejection{}, err
		}
		res.Header.Del(EffortHeader)
		if adjustedEffort != "" {
			res.Header.Set(EffortHeader, adjustedEffort)
		}
		res.Header.Del(OmittedHeader)
		if len(omitted) > 0 {
			res.Header.Set(OmittedHeader, strings.Join(omitted, ", "))
		}
		res.Header.Del(ProtocolHeader)
		if bridged {
			res.Header.Set(ProtocolHeader, "responses")
			if res.StatusCode == http.StatusOK {
				return convertResponse(res, x.Model, string(x.Body["stream"]) == "true")
			}
		}
		switch res.StatusCode {
		case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusNotFound:
		default:
			if capture > 0 && res.StatusCode >= 400 {
				_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, int64(capture+1)))
			}
			return res, Rejection{}, err
		}
		reason := describe(res.Body)
		if capture > debugLimit {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, int64(capture-debugLimit+1)))
		}
		res.Body.Close()
		res.Body = http.NoBody
		if res.StatusCode == http.StatusNotFound && reason.Code != "model_not_found" {
			return res, Rejection{Code: "upstream_not_found"}, nil
		}
		if reason.Param == "reasoning_effort" && x.Endpoint == "/chat/completions" {
			if reason.defaultConflict && x.Body["reasoning_effort"] == nil && res.StatusCode == 400 && x.CheckResponses != nil && ctx.Err() == nil {
				body := responsesBody(x.Body)
				if body == nil {
					reason.Hint = "当前 Chat 参数无法安全转换为 Responses，请检查工具和消息格式"
					return res, reason, nil
				}
				if !x.CheckResponses(ctx) {
					reason.Hint = "默认推理与工具冲突，Responses 函数工具验证未通过，请检查模型支持及调试日志"
					return res, reason, nil
				}
				x.Body, x.Endpoint, bridged = body, "/responses", true
				autoUsage = false
				continue
			}
			if usedToolDefault {
				reason.Hint = "已省略 reasoning_effort 使用模型默认值，仍有冲突，请核对该模型是否支持 Chat 函数工具"
				return res, reason, nil
			}
			if reason.replacement == defaultToolEffort {
				if x.Body["reasoning_effort"] == nil {
					reason.Hint = "当前已使用模型默认推理强度，请核对该模型是否支持 Chat 函数工具"
					return res, reason, nil
				}
				// A limit rename, minimal -> low and temperature removal may
				// already have consumed all three general compatibility retries.
				if res.StatusCode != http.StatusBadRequest || ctx.Err() != nil || !hasFunctionTool(x.Body["tools"]) {
					return res, reason, nil
				}
				delete(x.Body, "reasoning_effort")
				adjustedEffort = ""
				usedToolDefault = true
				omitted = append(omitted, reason.Param)
				continue
			}
			if reason.replacement == omitTemperature {
				if x.Body["temperature"] == nil {
					reason.Hint = "本次转发未包含 temperature，上游仍报告函数工具与推理冲突，请核对模型的工具能力及 Responses 支持"
					return res, reason, nil
				}
				if !hasFunctionTool(x.Body["tools"]) {
					reason.Hint = "本次请求没有函数工具，请核对上游的工具与采样参数要求"
					return res, reason, nil
				}
				reason.Param, reason.replacement = "temperature", "omit"
			} else if adjustedEffort == "low" && reason.replacement != disableReasoning {
				reason.Hint = "上游拒绝 minimal 后仍不接受 low，请核对模型支持的推理强度"
				return res, reason, nil
			} else if adjustedEffort == "none" {
				reason.Hint = "已按上游要求设置 reasoning_effort=none，仍被拒绝，请核对模型的工具支持"
				return res, reason, nil
			} else if reason.replacement != disableReasoning && x.Body["reasoning_effort"] == nil {
				reason.Hint = "本次转发未包含 reasoning_effort，上游仍报告此字段，请核对请求调试中的上游响应与模型要求"
			}
		}
		if attempt >= 3 || ctx.Err() != nil {
			return res, reason, nil
		}
		if autoUsage && reason.Param == "stream_options" && (res.StatusCode == 400 || res.StatusCode == 422) {
			if originalOptions == nil {
				delete(x.Body, "stream_options")
			} else {
				x.Body["stream_options"] = originalOptions
			}
			autoUsage = false
			continue
		}
		if res.StatusCode != http.StatusBadRequest || x.Endpoint != "/chat/completions" {
			return res, reason, nil
		}
		if reason.tryLow {
			var effort string
			if json.Unmarshal(x.Body["reasoning_effort"], &effort) == nil && effort == "minimal" {
				x.Body["reasoning_effort"] = json.RawMessage(`"low"`)
				adjustedEffort = "low"
				continue
			}
		}
		rename := reason.replacement == "max_tokens" || reason.replacement == "max_completion_tokens"
		if (rename && renamedLimit) || !reason.repair(x.Body) {
			return res, reason, nil
		}
		renamedLimit = renamedLimit || rename
		if reason.replacement == disableReasoning {
			adjustedEffort = "none"
			omitted = slices.DeleteFunc(omitted, func(name string) bool { return name == reason.Param })
		} else if reason.replacement == "omit" {
			omitted = append(omitted, reason.Param)
		}
	}
}
func sendOnce(ctx context.Context, client *http.Client, x Request) (*http.Response, error) {
	if x.Method == "" {
		x.Method = "POST"
	}
	if !Supported(x.Method, x.Endpoint) {
		return nil, errors.New("unsupported endpoint")
	}
	var body io.Reader
	h := ForwardHeaders(x.Headers)
	switch {
	case x.Form != nil:
		pr, pw := io.Pipe()
		writer := multipart.NewWriter(pw)
		h.Set("Content-Type", writer.FormDataContentType())
		done := make(chan struct{})
		go func() {
			defer close(done)
			err := writeForm(writer, x.Form)
			if err == nil {
				err = writer.Close()
			}
			pw.CloseWithError(err)
		}()
		defer func() { pr.Close(); <-done }()
		body = pr
	case x.Body != nil:
		if _, ok := x.Body["model"]; ok {
			x.Body["model"], _ = json.Marshal(x.Model)
		}
		raw, e := json.Marshal(x.Body)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(raw)
		h.Set("Content-Type", "application/json")
	case len(x.Raw) > 0:
		body = bytes.NewReader(x.Raw)
		h.Set("Content-Type", x.Headers.Get("Content-Type"))
	}
	req, e := http.NewRequestWithContext(ctx, x.Method, x.BaseURL+x.Endpoint, body)
	if e != nil {
		return nil, e
	}
	req.URL.RawQuery = x.Query
	req.Header = h
	req.Header.Set("Authorization", "Bearer "+string(x.Key))
	return client.Do(req)
}

func ForwardHeaders(in http.Header) http.Header {
	out := make(http.Header)
	for _, k := range []string{"Accept", "OpenAI-Beta", "OpenAI-Project", "OpenAI-Organization", "OpenAI-Safety-Identifier", "Idempotency-Key", "Range", "If-Range", "If-None-Match", "If-Match", "X-Client-Request-Id", "X-Stainless-Async", "X-Stainless-Poll-Helper", "X-Stainless-Custom-Poll-Interval"} {
		for _, v := range in.Values(k) {
			out.Add(k, v)
		}
	}
	return out
}

func writeForm(w *multipart.Writer, form *multipart.Form) error {
	for k, vs := range form.Value {
		for _, v := range vs {
			if err := w.WriteField(k, v); err != nil {
				return err
			}
		}
	}
	for _, files := range form.File {
		for _, file := range files {
			part, e := w.CreatePart(file.Header)
			if e != nil {
				return e
			}
			f, e := file.Open()
			if e != nil {
				return e
			}
			_, e = io.Copy(part, f)
			f.Close()
			if e != nil {
				return e
			}
		}
	}
	return nil
}
