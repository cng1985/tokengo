package gateway

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"github.com/cng1985/tokengo/internal/modules/usage"
	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/domain"
)

func (g *Gateway) socket(c *gin.Context, x ProxyRequest) {
	ctx := c.Request.Context()
	if domain.From(ctx).APILevel == "" {
		fail(c, 403, "实时连接需要项目密钥")
		return
	}
	m, key, e := g.resolve(ctx, &x)
	if e != nil {
		if f, ok := e.(failure); ok {
			fail(c, f.status, f.msg)
		} else {
			fail(c, 500, "路由失败")
		}
		return
	}
	address := "ws" + strings.TrimPrefix(g.providers[m.Provider], "http") + x.Endpoint
	if x.Query != "" {
		address += "?" + x.Query
	}
	h := ai.ForwardHeaders(x.Headers)
	h.Set("Authorization", "Bearer "+string(key))
	for _, p := range websocket.Subprotocols(c.Request) {
		if p == "openai-beta.realtime-v1" {
			h.Set("OpenAI-Beta", "realtime=v1")
		}
	}
	d := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	upstream, res, e := d.DialContext(ctx, address, h)
	if e != nil {
		if res != nil {
			res.Body.Close()
		}
		fail(c, 502, "上游未接受 WebSocket 连接")
		return
	}
	defer upstream.Close()
	upgrade := websocket.Upgrader{Subprotocols: []string{"realtime", "responses"}}
	client, e := upgrade.Upgrade(c.Writer, c.Request, nil)
	if e != nil {
		return
	}
	defer client.Close()
	client.SetReadLimit(16 << 20)
	upstream.SetReadLimit(16 << 20)
	stop := context.AfterFunc(ctx, func() { client.Close(); upstream.Close() })
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer upstream.Close()
		for {
			kind, data, err := client.ReadMessage()
			if err != nil {
				return
			}
			if kind == websocket.TextMessage {
				data, err = rewriteEvent(data, m)
				if err != nil {
					client.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1008, "invalid event or model"), time.Now().Add(time.Second))
					return
				}
			}
			if upstream.WriteMessage(kind, data) != nil {
				return
			}
		}
	}()
	for {
		kind, data, err := upstream.ReadMessage()
		if err != nil {
			break
		}
		if client.WriteMessage(kind, data) != nil {
			break
		}
		if kind == websocket.TextMessage {
			g.recordEvent(ctx, m, data)
		}
	}
	client.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1000, ""), time.Now().Add(time.Second))
	client.Close()
	upstream.Close()
	<-done
}

func rewriteEvent(data []byte, m Model) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	for _, name := range []string{"", "session", "response"} {
		fields := obj
		if name != "" {
			if obj[name] == nil {
				continue
			}
			fields = nil
			if err := json.Unmarshal(obj[name], &fields); err != nil {
				return nil, err
			}
		}
		if raw := fields["model"]; raw != nil {
			var model string
			if json.Unmarshal(raw, &model) != nil || model != m.Alias && model != m.Name {
				return nil, denied
			}
			fields["model"], _ = json.Marshal(m.Name)
			if name != "" {
				obj[name], _ = json.Marshal(fields)
			}
		}
	}
	return json.Marshal(obj)
}

func (g *Gateway) recordEvent(ctx context.Context, m Model, data []byte) {
	var event struct{ Type string }
	if json.Unmarshal(data, &event) != nil {
		return
	}
	switch event.Type {
	case "response.done", "response.completed", "response.failed", "response.incomplete":
	default:
		return
	}
	var obs usage.Observer
	obs.Feed(data)
	obs.Finish()
	s := domain.From(ctx)
	s.RequestID = random()[:32]
	write, cancel := context.WithTimeout(domain.With(context.WithoutCancel(ctx), s), 3*time.Second)
	defer cancel()
	_, _ = usage.New(g.db).Record(write, usage.UsageRequest{Alias: m.Alias, Provider: m.Provider, Origin: "api", Counts: obs.Counts, Failed: obs.Failed})
}
