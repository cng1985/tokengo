package usage

import (
	"strings"
	"testing"
)

func TestObserver(t *testing.T) {
	for _, s := range []struct {
		name, body     string
		stream, failed bool
		total          int64
	}{
		{"response", `{"usage":{"input_tokens":6,"output_tokens":2}}`, false, false, 8},
		{"duplicate SSE", "data: {\"usage\":{\"total_tokens\":9}}\r\n\r\ndata: {\"usage\":{\"total_tokens\":9}}\n\ndata: [DONE]", true, false, 9},
		{"nested", "data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n", true, false, 5},
		{"large line", strings.Repeat("x", maxCapture+1) + "\ndata: {\"usage\":{\"total_tokens\":4}}\ndata: [DONE]\n", true, false, 4},
		{"interrupted", "data: {}\n", true, true, -1},
		{"no usage", `{"choices":[]}`, false, false, -1},
	} {
		t.Run(s.name, func(t *testing.T) {
			o := Observer{Stream: s.stream}
			b := []byte(s.body)
			for len(b) > 0 {
				n := min(3, len(b))
				o.Feed(b[:n])
				b = b[n:]
			}
			o.Finish()
			total := int64(-1)
			if o.Counts != nil {
				total = o.Counts.Total
			}
			if total != s.total || o.Failed != s.failed {
				t.Errorf("total %d failed %t", total, o.Failed)
			}
		})
	}
}
