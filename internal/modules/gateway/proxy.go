package gateway

import (
	"encoding/json"
	"io"

	"github.com/gin-gonic/gin"

	"strings"
)

func (g *Gateway) list(c *gin.Context) {
	out, err := g.Models(c.Request.Context(), ModelSearch{})
	models := out.Data.Models
	if err != nil {
		fail(c, 500, "查询失败")
		return
	}
	data := make([]gin.H, 0, len(models))
	for _, m := range models {
		data = append(data, gin.H{"id": m.Alias, "object": "model", "created": m.CreatedAt.Unix(), "owned_by": m.Provider})
	}
	c.JSON(200, gin.H{"object": "list", "data": data})
}
func (g *Gateway) proxy(c *gin.Context) {
	var body map[string]json.RawMessage
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || json.Unmarshal(raw, &body) != nil {
		fail(c, 400, "请提交包含 model 的 JSON，最大 16 MiB")
		return
	}
	out, err := g.Forward(c.Request.Context(), ProxyRequest{strings.TrimPrefix(c.FullPath(), "/v1"), body})
	if err != nil {
		send[ProxyResponse](c)(out, err)
		return
	}
	res := out.Data.Upstream
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		status := res.StatusCode
		if status < 400 {
			status = 502
		}
		fail(c, status, "上游请求失败，请检查模型、密钥、额度和请求参数")
		return
	}
	stream := strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream")
	if stream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("X-Accel-Buffering", "no")
	} else {
		c.Header("Content-Type", "application/json")
	}
	c.Status(res.StatusCode)
	buf := make([]byte, 32768)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, e := c.Writer.Write(buf[:n]); e != nil {
				return
			}
			if stream {
				c.Writer.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
