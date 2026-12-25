package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

type responseEvent struct {
	Type, Delta, Arguments string
	Index                  int `json:"output_index"`
	Item                   outputItem
	Response               responseResult
}
type chatStream struct {
	w             io.Writer
	meta          responseResult
	started       bool
	calls         map[int]int
	arguments     map[int]bool
	text, refusal map[int]bool
}

// Closing the downstream pipe must interrupt both blocked writes and upstream reads.
type streamReader struct {
	*io.PipeReader
	upstream io.ReadCloser
}

func (r streamReader) Close() error {
	r.PipeReader.Close()
	return r.upstream.Close()
}
func bridgeStream(src io.ReadCloser, model string) io.ReadCloser {
	reader, writer := io.Pipe()
	go func() {
		s := chatStream{w: writer, meta: responseResult{Model: model}, calls: map[int]int{}, arguments: map[int]bool{}, text: map[int]bool{}, refusal: map[int]bool{}}
		err := s.run(src)
		if err != nil {
			fmt.Fprint(writer, "data: {\"error\":{\"message\":\"Responses stream failed\",\"type\":\"upstream_error\"}}\n\n")
		}
		writer.CloseWithError(err)
	}()
	return streamReader{reader, src}
}
func (s *chatStream) emit(delta object, finish any) error {
	choices := []object{{"index": 0, "delta": delta, "finish_reason": finish}}
	_, err := fmt.Fprintf(s.w, "data: %s\n\n", encode(s.meta.envelope(true, choices)))
	return err
}
func (s *chatStream) item(index int, item outputItem, done bool) error {
	switch item.Type {
	case "function_call":
		if _, ok := s.calls[index]; !ok {
			if item.CallID == "" || item.Name == "" {
				return badResponse
			}
			s.calls[index] = len(s.calls)
			call := item.call()
			call["index"] = s.calls[index]
			s.arguments[index] = item.Arguments != ""
			return s.emit(object{"tool_calls": []object{call}}, nil)
		}
		if done && !s.arguments[index] {
			return s.args(index, item.Arguments)
		}
	case "message":
		if !done {
			return nil
		}
		for _, part := range item.Content {
			if part.Type == "output_text" && !s.text[index] {
				if err := s.emit(object{"content": part.Text}, nil); err != nil {
					return err
				}
			}
			if part.Type == "refusal" && !s.refusal[index] {
				if err := s.emit(object{"refusal": part.Refusal}, nil); err != nil {
					return err
				}
			}
		}
		for _, part := range item.Content {
			if part.Type == "output_text" {
				s.text[index] = true
			}
			if part.Type == "refusal" {
				s.refusal[index] = true
			}
		}
	case "reasoning":
	default:
		return badResponse
	}
	return nil
}
func (s *chatStream) args(index int, delta string) error {
	i, ok := s.calls[index]
	if !ok {
		return badResponse
	}
	s.arguments[index] = true
	return s.emit(object{"tool_calls": []object{{"index": i, "function": object{"arguments": delta}}}}, nil)
}

func (s *chatStream) run(src io.Reader) error {
	scan := bufio.NewScanner(src)
	scan.Buffer(make([]byte, 32768), outputLimit)
	for scan.Scan() {
		raw, ok := bytes.CutPrefix(scan.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		var e responseEvent
		if json.Unmarshal(raw, &e) != nil {
			return badResponse
		}
		if e.Type == "error" || e.Type == "response.failed" || e.Type == "response.error" {
			return badResponse
		}
		if !s.started {
			s.started = true
			s.meta.ID = e.Response.ID
			s.meta.Created = e.Response.Created
			if e.Response.Model != "" {
				s.meta.Model = e.Response.Model
			}
			if err := s.emit(object{"role": "assistant", "content": ""}, nil); err != nil {
				return err
			}
		}
		var err error
		switch e.Type {
		case "response.output_item.added", "response.output_item.done":
			err = s.item(e.Index, e.Item, e.Type == "response.output_item.done")
		case "response.output_text.delta":
			s.text[e.Index] = true
			err = s.emit(object{"content": e.Delta}, nil)
		case "response.refusal.delta":
			s.refusal[e.Index] = true
			err = s.emit(object{"refusal": e.Delta}, nil)
		case "response.function_call_arguments.delta":
			err = s.args(e.Index, e.Delta)
		case "response.function_call_arguments.done":
			if !s.arguments[e.Index] {
				err = s.args(e.Index, e.Arguments)
			}
		case "response.completed", "response.incomplete":
			for i, item := range e.Response.Output {
				if err = s.item(i, item, true); err != nil {
					return err
				}
			}
			finish := e.Response.finish(len(s.calls) > 0)
			if finish == "" || (finish == "stop" && len(s.text) == 0 && len(s.refusal) == 0) {
				return badResponse
			}
			if err = s.emit(object{}, finish); err != nil {
				return err
			}
			if usage := e.Response.usage(); usage != nil {
				out := s.meta.envelope(true, []object{})
				out["usage"] = usage
				if _, err = fmt.Fprintf(s.w, "data: %s\n\n", encode(out)); err != nil {
					return err
				}
			}
			_, err = fmt.Fprint(s.w, "data: [DONE]\n\n")
			return err
		}
		if err != nil {
			return err
		}
	}
	return badResponse
}
