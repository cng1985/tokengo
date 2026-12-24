package usage

import (
	"bytes"
	"encoding/json"
)

// Observe bounded copies only. The original response goes to the caller unchanged.
const maxCapture = 4 << 20

type Observer struct {
	Stream    bool
	buf       []byte
	overflow  bool
	Counts    *Counts
	Failed    bool
	Completed bool
}
type report struct {
	Prompt     *int64 `json:"prompt_tokens"`
	Completion *int64 `json:"completion_tokens"`
	Input      *int64 `json:"input_tokens"`
	Output     *int64 `json:"output_tokens"`
	Total      *int64 `json:"total_tokens"`
}

func (o *Observer) Feed(data []byte) {
	for len(data) > 0 {
		n := len(data)
		end := false
		if o.Stream {
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				n = i + 1
				end = true
			}
		}
		if len(o.buf)+n > maxCapture {
			o.overflow = true
		}
		if !o.overflow {
			o.buf = append(o.buf, data[:n]...)
		}
		data = data[n:]
		if end {
			o.consume()
		}
	}
}
func (o *Observer) Finish() {
	o.consume()
	if o.Stream && !o.Completed {
		o.Failed = true
	}
}
func (o *Observer) consume() {
	line := bytes.TrimSpace(o.buf)
	o.buf = o.buf[:0]
	if o.overflow {
		o.overflow = false
		return
	}
	if o.Stream {
		if !bytes.HasPrefix(line, []byte("data:")) {
			return
		}
		line = bytes.TrimSpace(line[5:])
		if bytes.Equal(line, []byte("[DONE]")) {
			o.Completed = true
			return
		}
	}
	if len(line) == 0 {
		return
	}
	var event struct {
		Type     string
		Error    json.RawMessage
		Usage    *report
		Response struct{ Usage *report }
	}
	if json.Unmarshal(line, &event) != nil {
		return
	}
	switch event.Type {
	case "response.completed", "response.done", "image_generation.completed", "image_edit.completed", "speech.audio.done", "transcript.text.done", "thread.run.completed":
		o.Completed = true
	}
	if event.Type == "response.failed" || event.Type == "response.incomplete" || event.Type == "error" || len(event.Error) > 0 && string(event.Error) != "null" {
		o.Failed = true
	}
	v := event.Usage
	if v == nil {
		v = event.Response.Usage
	}
	if v == nil {
		return
	}
	if v.Input == nil {
		v.Input = v.Prompt
	}
	if v.Output == nil {
		v.Output = v.Completion
	}
	var c Counts
	if v.Input != nil {
		c.Input = *v.Input
	}
	if v.Output != nil {
		c.Output = *v.Output
	}
	if v.Total != nil {
		c.Total = *v.Total
	} else if v.Input != nil || v.Output != nil {
		c.Total = c.Input + c.Output
	} else {
		return
	}
	if c.Input < 0 || c.Output < 0 || c.Total < 0 {
		return
	}
	o.Counts = &c
}
