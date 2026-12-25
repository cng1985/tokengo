package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/cng1985/tokengo/internal/modules/usage"
	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/domain"

	"github.com/gin-gonic/gin"
)

func (g *Gateway) list(c *gin.Context, path string) {
	out, err := g.Models(c.Request.Context(), ModelSearch{})
	models := out.Data.Models
	if err != nil {
		fail(c, 500, "查询失败")
		return
	}
	data := make([]gin.H, 0, len(models))
	for _, m := range models {
		if path != "/models" {
			if m.Alias == strings.TrimPrefix(path, "/models/") {
				c.JSON(200, gin.H{"id": m.Alias, "object": "model", "created": m.CreatedAt.Unix(), "owned_by": m.Provider})
				return
			}
			continue
		}
		data = append(data, gin.H{"id": m.Alias, "object": "model", "created": m.CreatedAt.Unix(), "owned_by": m.Provider})
	}
	if path != "/models" {
		missing(c, "alias_not_found", aliasMissing.msg)
		return
	}
	c.JSON(200, gin.H{"object": "list", "data": data})
}
func (g *Gateway) proxy(c *gin.Context) {
	r := c.Request
	path := clientPath(c)
	baseOnly := r.URL.Path == "/v1" || r.URL.Path == "/v1/"
	if baseOnly {
		switch r.Method {
		case "GET":
			path = "/models"
		case "POST":
			path = "/chat/completions"
		}
	}
	x := ProxyRequest{Method: r.Method, Endpoint: path, Headers: r.Header, Query: r.URL.RawQuery, Alias: r.Header.Get("X-TokenGo-Model")}
	if r.Method == "GET" && strings.HasPrefix(path, "/models/") && aliasPattern.MatchString(strings.TrimPrefix(path, "/models/")) {
		g.list(c, path)
		return
	}
	if r.Method == "GET" && websocket.IsWebSocketUpgrade(r) && ai.SocketPath(path) {
		g.socket(c, x)
		return
	}
	if !ai.Supported(r.Method, path) {
		missing(c, "endpoint_not_found", "TokenGo 未匹配到该接口，请检查请求方法和路径，聊天应使用 POST /v1/chat/completions")
		return
	}
	if !ai.Allowed(domain.From(r.Context()).APILevel, r.Method, path) {
		fail(c, 403, "当前密钥权限不足，请检查项目或管理权限")
		return
	}
	if r.Method == "GET" && path == "/models" {
		g.list(c, path)
		return
	}
	if r.ContentLength != 0 {
		var err error
		switch strings.ToLower(c.ContentType()) {
		case "multipart/form-data":
			err = r.ParseMultipartForm(4 << 20)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
				x.Form = r.MultipartForm
			}
		case "application/sdp", "application/octet-stream", "audio/wav", "audio/mpeg":
			x.Raw, err = io.ReadAll(r.Body)
		default:
			var b []byte
			b, err = io.ReadAll(r.Body)
			if err == nil && len(b) > 0 {
				err = json.Unmarshal(b, &x.Body)
				if x.Body == nil {
					fail(c, 400, "需要 JSON 对象")
					return
				}
			}
		}
		if err != nil {
			var large *http.MaxBytesError
			if errors.As(err, &large) {
				fail(c, 413, "请求过大")
				return
			}
			fail(c, 400, "无效的请求内容")
			return
		}
	}
	if baseOnly && x.Body["messages"] == nil {
		fail(c, 400, "请指定完整接口路径，例如 /v1/responses 或 /v1/chat/completions")
		return
	}
	g.relay(c, "api", x)
}
func upstreamFailure(c *gin.Context, result ProxyResponse, source, endpoint string) {
	status := result.Upstream.StatusCode
	if status < 400 || status > 599 {
		status = 502
	}
	reason := result.Rejection
	msg := "上游服务异常，请稍后重试"
	switch status {
	case 401:
		msg = "上游密钥无效，请重新填写 API Key"
	case 403:
		msg = "上游拒绝访问，请核对模型权限和服务区域"
	case 404:
		reason.Code = "upstream_not_found"
		msg = "已匹配 TokenGo 模型别名，上游未找到资源。请检查接口类型、模型名或资源 ID"
		if result.Rejection.Code == "model_not_found" {
			reason = result.Rejection
			msg = reason.Hint
		}
		c.Set("error_code", reason.Code)
	case 400, 422:
		msg = reason.Hint
		if reason.Param != "" {
			msg = "参数 " + reason.Param + "：" + msg
		}
	case 429:
		msg = "上游限流或额度不足，请检查账户额度或稍后重试"
	}
	id := domain.From(c.Request.Context()).RequestID
	slog.Warn("upstream rejected request", "request_id", id, "provider", result.Provider, "endpoint", endpoint, "status", status, "code", reason.Code, "param", reason.Param)
	msg += "（" + result.Provider + " " + endpoint + "，上游 HTTP " + strconv.Itoa(status) + "，请求 ID " + id + "）"
	if source != "api" {
		// An upstream 401 must not invalidate the user's web session.
		fail(c, 502, msg)
		return
	}
	details := gin.H{"message": msg, "type": http.StatusText(status)}
	if reason.Code != "" {
		details["code"] = reason.Code
	}
	if reason.Param != "" {
		details["param"] = reason.Param
	}
	c.AbortWithStatusJSON(status, gin.H{"error": details})
}
func (g *Gateway) relay(c *gin.Context, origin string, x ProxyRequest) {
	start := time.Now()
	ctx := c.Request.Context()
	clientOptions := x.Body["stream_options"]
	x.allowBridge = origin == "api"
	out, err := g.Forward(ctx, x)
	var obs usage.Observer
	success := false
	recorded := false
	record := func() {
		if recorded || out.Data.Provider == "" {
			return
		}
		recorded = true
		write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_, e := usage.New(g.db).Record(write, usage.UsageRequest{Alias: out.Data.Alias, Provider: out.Data.Provider, Origin: origin, Counts: obs.Counts, Failed: !success || obs.Failed})
		if e != nil {
			slog.Error("usage write failed", "request_id", domain.From(ctx).RequestID)
		}
	}
	defer record()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			fail(c, 504, "上游响应超时")
			return
		}
		if origin == "api" && errors.Is(err, aliasMissing) {
			missing(c, "alias_not_found", aliasMissing.msg)
			return
		}
		send[ProxyResponse](c)(out, err)
		return
	}
	res := out.Data.Upstream
	defer res.Body.Close()
	for k, vs := range res.Header {
		lower := strings.ToLower(k)
		if strings.HasPrefix(lower, "x-ratelimit-") || strings.HasPrefix(lower, "openai-processing-") {
			c.Header(k, vs[0])
		}
	}
	for _, k := range []string{ai.ProtocolHeader, ai.OmittedHeader, ai.EffortHeader, "Content-Range", "Accept-Ranges", "ETag", "Last-Modified", "Retry-After", "Retry-After-Ms", "OpenAI-Version", "OpenAI-Poll-After-Ms", "X-Should-Retry"} {
		if v := res.Header.Get(k); v != "" {
			c.Header(k, v)
		}
	}
	if res.StatusCode == 304 {
		c.Status(304)
		success = true
		return
	}
	if res.StatusCode >= 300 {
		if res.Header.Get(ai.ProtocolHeader) == "responses" {
			x.Endpoint = "/responses"
		}
		upstreamFailure(c, out.Data, origin, x.Endpoint)
		return
	}
	if origin == "test" {
		raw, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
		obs.Feed(raw)
		obs.Finish()
		if x.Body["tools"] != nil {
			if e != nil || obs.Failed || !validToolProbe(x.Endpoint, raw) {
				fail(c, 502, "未收到有效的函数调用，请检查模型是否支持指定工具和参数")
				return
			}
		} else if e != nil || obs.Failed || !validProbe(x.Endpoint, raw) {
			fail(c, 502, "上游未返回有效结果，请检查所选接口与模型")
			return
		}
		elapsed := time.Since(start).Milliseconds()
		success = true
		record()
		c.JSON(200, gin.H{"ok": true, "latency_ms": elapsed, "usage": obs.Counts})
		return
	}
	typ := res.Header.Get("Content-Type")
	if typ == "" {
		typ = "application/json"
	}
	if x.Method == "GET" || x.Method == "DELETE" || strings.HasSuffix(x.Endpoint, "/content") {
		downloadHeaders(c, res)
	}
	if loc, err := res.Location(); err == nil && strings.HasPrefix(loc.Path, "/v1/realtime/calls/") && ai.Supported("POST", strings.TrimPrefix(loc.Path, "/v1")+"/accept") {
		c.Header("Location", loc.Path)
	}
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	obs.Stream = strings.HasPrefix(typ, "text/event-stream")
	observe := x.Method != "GET" && x.Method != "DELETE" && (obs.Stream || strings.Contains(typ, "json") || strings.HasPrefix(typ, "text/plain"))

	if obs.Stream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("X-Accel-Buffering", "no")
	} else {
		c.Header("Content-Type", typ)
	}
	c.Status(res.StatusCode)
	// Send modifies options only for the upstream. Do not expose its extra
	// usage-only chunk to clients expecting a choice on every data event.
	if obs.Stream && !bytes.Equal(clientOptions, x.Body["stream_options"]) {
		success = relayMeteredStream(c.Writer, res.Body, &obs)
		return
	}
	buf := make([]byte, 32768)
	for {
		n, e := res.Body.Read(buf)
		if n > 0 {
			if observe {
				obs.Feed(buf[:n])
			}
			if _, w := c.Writer.Write(buf[:n]); w != nil {
				return
			}
			if obs.Stream || strings.HasPrefix(typ, "audio/") {
				c.Writer.Flush()
			}
		}
		if e != nil {
			if observe {
				obs.Finish()
			}
			success = e == io.EOF
			return
		}
	}
}

func downloadHeaders(c *gin.Context, res *http.Response) {
	if v := res.Header.Get("Content-Disposition"); v != "" {
		c.Header("Content-Disposition", v)
	}
	if strings.HasSuffix(c.Param("path"), "/content") && res.Header.Get("Content-Disposition") == "" {
		c.Header("Content-Disposition", "attachment")
	}
}
