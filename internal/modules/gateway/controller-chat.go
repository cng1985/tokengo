package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/modules/usage"
)

func (g *Gateway) stats(global bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		days, e := strconv.Atoi(c.DefaultQuery("days", "7"))
		page, p := strconv.Atoi(c.DefaultQuery("page", "1"))
		if e != nil || p != nil {
			fail(c, 400, "统计参数错误")
			return
		}
		search := usage.UsageSearch{Global: global, Days: days, Page: page, Group: c.Query("group")}
		if raw, present := c.GetQuery("key_id"); present {
			id, err := strconv.ParseUint(raw, 10, 63)
			if err != nil {
				fail(c, 400, "无效的密钥编号")
				return
			}
			keyID := uint(id)
			search.KeyID = &keyID
		}
		out, err := usage.New(g.db).Search(c.Request.Context(), search)
		switch {
		case errors.Is(err, usage.ErrDenied):
			fail(c, 403, "无访问权限")
		case errors.Is(err, usage.ErrRange):
			fail(c, 400, "无效的统计周期、分组或页码")
		case err != nil:
			fail(c, 500, "读取统计失败")
		default:
			c.JSON(200, out.Data)
		}
	}
}
func (g *Gateway) chat(c *gin.Context) {
	var x ChatRequest
	if c.ShouldBindJSON(&x) != nil || len(x.Messages) < 1 || len(x.Messages) > 64 || x.Messages[len(x.Messages)-1].Role != "user" {
		fail(c, 400, "请新建对话或检查消息数量")
		return
	}
	for _, m := range x.Messages {
		if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Content) == "" || utf8.RuneCountInString(m.Content) > 32000 {
			fail(c, 400, "消息不能为空，且每条最多 32000 字")
			return
		}
	}
	messages, _ := json.Marshal(x.Messages)
	model, _ := json.Marshal(x.Model)
	g.relay(c, "chat", ProxyRequest{Endpoint: "/chat/completions", Body: map[string]json.RawMessage{
		"model": model, "messages": messages, "stream": json.RawMessage("true"), "stream_options": json.RawMessage(`{"include_usage":true}`)}})
}
func (g *Gateway) testModel(c *gin.Context) {
	var x ModelTestRequest
	if c.ShouldBindJSON(&x) != nil {
		fail(c, 400, "无效的测试请求")
		return
	}
	model, _ := json.Marshal(x.Model)
	b := map[string]json.RawMessage{"model": model}
	var endpoint string
	switch x.Mode {
	case "", "chat":
		endpoint = "/chat/completions"
		b["messages"] = json.RawMessage(`[{"role":"user","content":"Reply only OK"}]`)
	case "tools", "responses_tools":
		endpoint = toolProbe(x.Mode, b)
	case "embeddings":
		endpoint = "/embeddings"
		b["input"] = json.RawMessage(`"OK"`)
	case "responses":
		endpoint = "/responses"
		b["input"] = json.RawMessage(`"Reply only OK"`)
		b["store"] = json.RawMessage("false")
	default:
		fail(c, 400, "不支持的接口")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	g.relay(c, "test", ProxyRequest{Endpoint: endpoint, Body: b, BindingID: x.BindingID})
}
func validProbe(path string, b []byte) bool {
	var x struct {
		Choices []struct{ Message struct{ Content string } }
		Data    []struct{ Embedding []float64 }
		Status  string
		Output  []struct{ Content []struct{ Text string } }
	}
	if json.Unmarshal(b, &x) != nil {
		return false
	}
	switch path {
	case "/chat/completions":
		return len(x.Choices) > 0 && strings.TrimSpace(x.Choices[0].Message.Content) != ""
	case "/embeddings":
		return len(x.Data) > 0 && len(x.Data[0].Embedding) > 0
	case "/responses":
		if x.Status == "completed" {
			for _, o := range x.Output {
				for _, item := range o.Content {
					if strings.TrimSpace(item.Text) != "" {
						return true
					}
				}
			}
		}
	}
	return false
}
