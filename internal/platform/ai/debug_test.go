package ai

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDebugBounds(t *testing.T) {
	var result Attempt
	trace := Trace{Content: true, Save: func(a Attempt) { result = a }}
	x := Request{Form: &multipart.Form{Value: map[string][]string{"model": {"audio"}, "api_key": {"do-not-store"}}, File: map[string][]*multipart.FileHeader{"file": {{Filename: "do-not-store"}}}}}
	params := string(trace.parameters(x, false))
	if strings.Contains(params, "do-not-store") || !strings.Contains(params, "audio") {
		t.Fatal("form fields")
	}
	data := strings.Repeat("X", debugLimit+1024)
	for _, typ := range []string{"audio/mpeg", "application/json", "text/event-stream"} {
		res := &http.Response{Header: http.Header{"Content-Type": {typ}}, StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}
		trace.observe(x, nil, 1, time.Now(), res)
		got, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || string(got) != data || len(result.Response) > debugLimit || strings.Contains(string(result.Response), "XXX") {
			t.Fatal(typ)
		}
		if typ != "audio/mpeg" && !result.Truncated {
			t.Error("limit not marked")
		}
	}
	trace.observe(x, nil, 1, time.Now(), nil)
	if result.Status != 0 || !json.Valid(result.Response) {
		t.Error("connection error")
	}
}
