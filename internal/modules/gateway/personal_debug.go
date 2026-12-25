package gateway

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/domain"
	"github.com/cng1985/tokengo/internal/platform/response"
)

type personalDebug struct {
	changeMu sync.Mutex
	mu       sync.RWMutex
	windows  map[uint]*debugWindow
}

func attemptSize(a ai.Attempt) int { return len(a.Client) + len(a.Request) + len(a.Response) }

func (d *personalDebug) lookup(id uint) *debugWindow {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.windows[id]
}

func (d *personalDebug) trace(ctx context.Context, m Model, x ProxyRequest) *ai.Trace {
	w := d.lookup(domain.From(ctx).ActorID)
	if w == nil {
		return nil
	}
	t := w.trace(ctx, m, x)
	if t != nil {
		t.Personal = true
	}
	return t
}

const maxPersonalWindows = 32

// Never hold the registry lock during audit I/O. Forwarding only needs lookup.
func (d *personalDebug) full(user uint) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, w := range d.windows {
		if !w.active() {
			delete(d.windows, id)
		}
	}
	return len(d.windows) >= maxPersonalWindows && d.windows[user] == nil
}

func (d *personalDebug) set(id uint, enabled bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if old := d.windows[id]; old != nil {
		old.reset(0, false, 0)
		delete(d.windows, id)
	}
	if enabled {
		if d.windows == nil {
			d.windows = make(map[uint]*debugWindow)
		}
		w := &debugWindow{}
		w.reset(id, true, 15*time.Minute)
		d.windows[id] = w
	}
}

func (g *Gateway) myDebug(c *gin.Context) {
	var x DebugRequest
	if c.Request.Method == http.MethodPost && (c.ShouldBindJSON(&x) != nil || x.Enabled == nil || x.UserID != 0) {
		fail(c, 400, "请指定本人调试日志的开关")
		return
	}
	send[DebugResponse](c)(g.PersonalDebug(c.Request.Context(), x))
}

func (g *Resource) PersonalDebug(ctx context.Context, x DebugRequest) (response.Response[DebugResponse], error) {
	var empty response.Response[DebugResponse]
	s := domain.From(ctx)
	if !auth.Allowed(ctx, auth.Self) || s.KeyID != 0 || x.UserID != 0 {
		return empty, denied
	}
	d := &g.personal
	if x.Enabled != nil {
		d.changeMu.Lock()
		defer d.changeMu.Unlock()
		action := "关闭并清空个人调试日志"
		if *x.Enabled {
			if d.full(s.ActorID) {
				return empty, failure{429, "调试人数已达上限，请稍后重试"}
			}
			action = "开启个人调试日志"
		} else {
			// Always honor stop, even if the audit store is temporarily unavailable.
			d.set(s.ActorID, false)
		}
		if err := g.personalDebugAudit(ctx, action); err != nil {
			if !*x.Enabled {
				return empty, failure{409, "日志已清空，但操作审计写入失败"}
			}
			return empty, failure{409, "无法开启个人调试日志"}
		}
		if *x.Enabled {
			d.set(s.ActorID, true)
		}
	}
	w := d.lookup(s.ActorID)
	if w == nil {
		return response.OK(DebugResponse{Entries: []ai.Attempt{}}), nil
	}
	return response.OK(w.snapshot()), nil
}
