package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/modules/usage"
)

// Inspect one SSE line at a time. Long lines pass through in bounded fragments.
func relayMeteredStream(w gin.ResponseWriter, src io.Reader, obs *usage.Observer) bool {
	reader := bufio.NewReaderSize(src, 32<<10)
	fragment, skipBlank := false, false
	for {
		line, err := reader.ReadSlice('\n')
		if len(line) > 0 {
			obs.Feed(line)
			hide := !fragment && err != bufio.ErrBufferFull && usageOnly(line)
			separator := skipBlank && len(bytes.TrimSpace(line)) == 0
			skipBlank = hide
			if !hide && !separator {
				if _, e := w.Write(line); e != nil {
					return false
				}
				w.Flush()
			}
		}
		fragment = err == bufio.ErrBufferFull
		if err != nil && !fragment {
			obs.Finish()
			return err == io.EOF
		}
	}
}

func usageOnly(line []byte) bool {
	data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
	if !ok || !bytes.Contains(data, []byte(`"usage"`)) {
		return false
	}
	var chunk struct {
		Choices []json.RawMessage
		Usage   *struct{}
		Error   json.RawMessage
	}
	return json.Unmarshal(data, &chunk) == nil && chunk.Choices != nil && len(chunk.Choices) == 0 && chunk.Usage != nil && chunk.Error == nil
}
