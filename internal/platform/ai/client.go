// Package ai implements the outbound OpenAI-compatible protocol.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

type Request struct {
	Endpoint, BaseURL, Model string
	Key                      []byte
	Body                     map[string]json.RawMessage
}

func Send(ctx context.Context, client *http.Client, x Request) (*http.Response, Rejection, error) {
	for attempt := 0; ; attempt++ {
		res, err := sendOnce(ctx, client, x)
		if err != nil || res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusUnprocessableEntity {
			return res, Rejection{}, err
		}
		reason := describe(res.Body)
		res.Body.Close()
		res.Body = http.NoBody
		if attempt != 0 || ctx.Err() != nil || res.StatusCode != http.StatusBadRequest || x.Endpoint != "/chat/completions" || !reason.repair(x.Body) {
			return res, reason, nil
		}
	}
}
func sendOnce(ctx context.Context, client *http.Client, x Request) (*http.Response, error) {
	switch x.Endpoint {
	case "/chat/completions", "/responses", "/embeddings":
	default:
		return nil, errors.New("unsupported endpoint")
	}
	x.Body["model"], _ = json.Marshal(x.Model)
	raw, e := json.Marshal(x.Body)
	if e != nil {
		return nil, e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, x.BaseURL+x.Endpoint, bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+string(x.Key))
	req.Header.Set("Content-Type", "application/json")
	return client.Do(req)
}
