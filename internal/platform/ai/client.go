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
	"time"
)

type Request struct {
	Trace                    *Trace
	Endpoint, BaseURL, Model string
	Method, Query            string
	Headers                  http.Header
	Form                     *multipart.Form
	Raw                      []byte
	Key                      []byte
	Body                     map[string]json.RawMessage
}

const OmittedHeader = "X-TokenGo-Omitted-Parameter"

func Send(ctx context.Context, client *http.Client, x Request) (*http.Response, Rejection, error) {
	var original json.RawMessage
	if x.Trace != nil {
		original = x.Trace.parameters(x, true)
	}
	var omitted string
	for attempt := 0; ; attempt++ {
		var start time.Time
		if x.Trace != nil {
			start = time.Now()
		}
		res, err := sendOnce(ctx, client, x)
		if x.Trace != nil {
			x.Trace.observe(x, original, attempt+1, start, res)
		}
		if err != nil {
			return res, Rejection{}, err
		}
		res.Header.Del(OmittedHeader)
		if omitted != "" {
			res.Header.Set(OmittedHeader, omitted)
		}
		switch res.StatusCode {
		case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusNotFound:
		default:
			if x.Trace != nil && res.StatusCode >= 400 {
				_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, debugLimit+1))
			}
			return res, Rejection{}, err
		}
		reason := describe(res.Body)
		res.Body.Close()
		res.Body = http.NoBody
		if res.StatusCode == http.StatusNotFound && reason.Code != "model_not_found" {
			return res, Rejection{Code: "upstream_not_found"}, nil
		}
		if attempt != 0 || ctx.Err() != nil || res.StatusCode != http.StatusBadRequest || x.Endpoint != "/chat/completions" || !reason.repair(x.Body) {
			return res, reason, nil
		}
		if reason.replacement == "omit" {
			omitted = reason.Param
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
