package ai

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

func TestPersonalErrorBody(t *testing.T) {
	message := strings.Repeat("x", debugLimit+1000) + " unsupported_value: minimal"
	raw := `{"error":{"code":"unsupported_value","message":"` + message + `","param":"reasoning_effort"}}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		io.WriteString(w, raw)
	}))
	defer upstream.Close()
	var personal, admin Attempt
	req := Request{BaseURL: upstream.URL, Endpoint: "/chat/completions", Model: "test", Body: map[string]json.RawMessage{"model": json.RawMessage(`"test"`), "input": json.RawMessage(`"` + message + `"`)},
		Trace: &Trace{Save: func(a Attempt) { admin = a }}, PersonalTrace: &Trace{Content: true, Personal: true, Save: func(a Attempt) { personal = a }}}
	res, _, err := Send(t.Context(), upstream.Client(), req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !admin.Truncated || strings.Contains(string(admin.Response), "minimal") || strings.Contains(string(admin.Client), "minimal") {
		t.Fatal("admin bounds")
	}
	if personal.Truncated || !strings.Contains(string(personal.Response), message) || !strings.Contains(string(personal.Client), message) {
		t.Fatal("incomplete report")
	}
}
