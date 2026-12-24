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

func Send(ctx context.Context, client *http.Client, x Request) (*http.Response, error) {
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
