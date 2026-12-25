package ai

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Trace exists only for an explicitly selected user's inference requests.
type Trace struct {
	RequestID, Provider, Alias string
	Content, Personal          bool
	Save                       func(Attempt)
}

type Attempt struct {
	At        time.Time       `json:"at"`
	RequestID string          `json:"request_id"`
	Provider  string          `json:"provider"`
	Endpoint  string          `json:"endpoint"`
	Alias     string          `json:"alias"`
	Number    int             `json:"attempt"`
	Status    int             `json:"status"`
	Elapsed   int64           `json:"elapsed_ms"`
	Client    json.RawMessage `json:"client"`
	Request   json.RawMessage `json:"request"`
	Response  json.RawMessage `json:"response"`
	Truncated bool            `json:"truncated"`
}

const debugLimit = 32 << 10

var (
	privateField = regexp.MustCompile(`(?i)password|passwd|secret|authorization|cookie|credential|api[-_]?key|access[-_]?token|refresh[-_]?token|^token$|^key$|headers|b64_json|base64|image_url|file_data|input_audio|encrypted_content|signature|^data$|^embedding$|^audio$|^file$|^url$|private[-_]?key|^arguments$|^metadata$`)
	credential   = regexp.MustCompile(`(?i)sk-[a-z0-9_-]+|bearer\s+[^\s"',]+|(?:api[_-]?key|password|token|secret)\s*[:=]\s*[^\s"',]+`)
)

const hidden = "[已隐藏]"

func (t *Trace) limit() int {
	if t.Personal {
		return 1 << 20
	}
	return debugLimit
}

func (t *Trace) oversized() json.RawMessage {
	if t.Personal {
		return json.RawMessage(`"超过 1 MiB，已省略"`)
	}
	return json.RawMessage(`"超过 32 KiB，已省略"`)
}

func (t *Trace) clean(raw []byte, key string) json.RawMessage {
	if len(raw) > t.limit() {
		return t.oversized()
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if dec.Decode(&value) != nil {
		return json.RawMessage(`"非 JSON 或内容不完整，已省略"`)
	}
	scrub := func(s string) string {
		if key != "" {
			s = strings.ReplaceAll(s, key, hidden)
		}
		return credential.ReplaceAllString(s, hidden)
	}
	var filter func(string, any, int) any
	filter = func(field string, v any, depth int) any {
		if !t.Content {
			switch field {
			case "content", "input", "prompt", "instructions", "message", "text", "arguments", "tools", "functions", "response_format", "output_text":
				return hidden
			}
		}
		if depth > 24 || privateField.MatchString(field) {
			return hidden
		}
		switch val := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(val))
			for k, item := range val {
				out[scrub(k)] = filter(k, item, depth+1)
			}
			return out
		case []any:
			for i, item := range val {
				val[i] = filter(field, item, depth+1)
			}
		case string:
			if !t.Content {
				switch field {
				case "model", "role", "type", "code", "param", "reasoning_effort", "effort", "finish_reason", "status", "object", "service_tier", "verbosity", "voice", "size", "quality", "encoding_format":
				default:
					return hidden
				}
			}
			if strings.HasPrefix(val, "data:") {
				return hidden
			}
			return scrub(val)
		}
		return v
	}
	b, _ := json.Marshal(filter("", value, 0))
	if len(b) > t.limit() {
		return t.oversized()
	}
	return b
}

func (t *Trace) parameters(x Request, client bool) json.RawMessage {
	var raw []byte
	switch {
	case x.Body != nil:
		size := 0
		for k, v := range x.Body {
			size += len(k) + len(v)
			if size > t.limit() {
				return t.oversized()
			}
		}
		raw, _ = json.Marshal(x.Body)
	case x.Form != nil:
		values := make(map[string][]string)
		size := 0
		for k, vs := range x.Form.Value {
			for _, v := range vs {
				size += len(k) + len(v)
				if size > t.limit() {
					return t.oversized()
				}
			}
			values[k] = vs
		}
		if client && values["model"] != nil {
			values["model"] = []string{t.Alias}
		}
		raw, _ = json.Marshal(values)
	default:
		return json.RawMessage(`"无 JSON 参数"`)
	}
	return t.clean(raw, string(x.Key))
}

type traceBody struct {
	mu sync.Mutex
	io.ReadCloser
	buffer []byte
	entry  Attempt
	trace  *Trace
	key    string
	stream bool
	binary bool
}

func (b *traceBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.binary {
		take := min(n, b.trace.limit()-len(b.buffer))
		b.buffer = append(b.buffer, p[:take]...)
		if take < n {
			b.entry.Truncated = true
		}
	}
	return n, err
}
func (b *traceBody) Close() error {
	err := b.ReadCloser.Close()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.entry.Elapsed = time.Since(b.entry.At).Milliseconds()
	switch {
	case b.binary:
		b.entry.Response = json.RawMessage(`"二进制响应已省略"`)
	case b.stream:
		events := []json.RawMessage{}
		total := 2
		for _, line := range bytes.Split(b.buffer, []byte("\n")) {
			payload, ok := bytes.CutPrefix(line, []byte("data:"))
			if !ok {
				continue
			}
			payload = bytes.TrimSpace(payload)
			var event json.RawMessage
			if bytes.Equal(payload, []byte("[DONE]")) {
				event = json.RawMessage(`"[DONE]"`)
			} else if json.Valid(payload) {
				event = b.trace.clean(payload, b.key)
			} else {
				continue
			}
			total += len(event) + 1
			if total > b.trace.limit() {
				b.entry.Truncated = true
				break
			}
			events = append(events, event)
		}
		b.entry.Response, _ = json.Marshal(events)
	case b.entry.Truncated:
		b.entry.Response = b.trace.oversized()
	case len(b.buffer) > 0:
		b.entry.Response = b.trace.clean(b.buffer, b.key)
	}
	b.trace.Save(b.entry)
	return err
}

func (t *Trace) observe(x Request, client json.RawMessage, n int, start time.Time, res *http.Response) {
	entry := Attempt{At: start, RequestID: t.RequestID, Provider: t.Provider, Endpoint: x.Endpoint, Alias: credential.ReplaceAllString(t.Alias, hidden), Number: n, Client: client, Request: t.parameters(x, false)}
	if res == nil {
		entry.Elapsed = time.Since(start).Milliseconds()
		entry.Response = json.RawMessage(`"上游连接失败或请求已取消"`)
		t.Save(entry)
		return
	}
	entry.Status = res.StatusCode
	if res.ContentLength > int64(t.limit()) {
		entry.Truncated = true
	}
	typ := strings.ToLower(res.Header.Get("Content-Type"))
	stream := strings.HasPrefix(typ, "text/event-stream")
	binary := !stream && typ != "" && !strings.Contains(typ, "json") && !strings.HasPrefix(typ, "text/plain")
	res.Body = &traceBody{ReadCloser: res.Body, trace: t, entry: entry, key: string(x.Key), stream: stream, binary: binary}
}
