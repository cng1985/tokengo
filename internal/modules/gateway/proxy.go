package gateway

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strings"
)

func (g *Gateway) list(c *gin.Context) {
	var models []Model
	if g.db.Where("user_id=?", user(c).ID).Find(&models).Error != nil {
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
	var alias string
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || json.Unmarshal(raw, &body) != nil || json.Unmarshal(body["model"], &alias) != nil || alias == "" {
		fail(c, 400, "请提交包含 model 的 JSON，最大 16 MiB")
		return
	}
	var m Model
	if g.db.Where("user_id=? AND alias=?", user(c).ID, alias).First(&m).Error != nil {
		fail(c, 404, "模型不存在")
		return
	}
	key, e := g.box.Open(nil, nil, m.Secret, []byte(m.Provider))
	if e != nil {
		fail(c, 500, "密钥无法读取")
		return
	}
	body["model"], _ = json.Marshal(m.Name)
	raw, e = json.Marshal(body)
	if e != nil {
		fail(c, 400, "请求无效")
		return
	}
	target := g.providers[m.Provider] + strings.TrimPrefix(c.FullPath(), "/v1")
	req, e := http.NewRequestWithContext(c.Request.Context(), "POST", target, bytes.NewReader(raw))
	if e != nil {
		fail(c, 500, "上游配置错误")
		return
	}
	req.Header.Set("Authorization", "Bearer "+string(key))
	req.Header.Set("Content-Type", "application/json")
	res, e := g.client.Do(req)
	if e != nil {
		fail(c, 502, "无法连接上游服务")
		return
	}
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
