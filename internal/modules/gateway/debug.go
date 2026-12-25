package gateway

import (
	"context"
	"sync"
	"time"

	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/auth"
	"github.com/cng1985/tokengo/internal/platform/domain"
	"github.com/cng1985/tokengo/internal/platform/response"
)

type DebugRequest struct {
	Enabled *bool `json:"enabled"`
	UserID  uint  `json:"user_id"`
	Content bool  `json:"content"`
}
type DebugResponse struct {
	UserID  uint         `json:"user_id"`
	Content bool         `json:"content"`
	Expires int64        `json:"expires"`
	Entries []ai.Attempt `json:"entries"`
}

type debugWindow struct {
	changeMu   sync.Mutex
	mu         sync.Mutex
	generation uint64
	timer      *time.Timer
	state      DebugResponse
}

func (w *debugWindow) reset(user uint, content bool, duration time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	w.generation++
	w.state = DebugResponse{}
	if user == 0 {
		return
	}
	gen := w.generation
	w.state = DebugResponse{UserID: user, Content: content, Expires: time.Now().Add(duration).UnixMilli()}
	w.timer = time.AfterFunc(duration, func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		if gen == w.generation {
			w.state = DebugResponse{}
			w.generation++
			w.timer = nil
		}
	})
}
func (w *debugWindow) active() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Now().UnixMilli() < w.state.Expires
}
func (w *debugWindow) snapshot() DebugResponse {
	w.mu.Lock()
	defer w.mu.Unlock()
	if time.Now().UnixMilli() >= w.state.Expires {
		return DebugResponse{Entries: []ai.Attempt{}}
	}
	s := w.state
	s.Entries = append([]ai.Attempt{}, w.state.Entries...)
	return s
}

func (w *debugWindow) trace(ctx context.Context, m Model, x ProxyRequest) *ai.Trace {
	s := domain.From(ctx)
	w.mu.Lock()
	defer w.mu.Unlock()
	if s.ActorID == 0 || s.ActorID != w.state.UserID || time.Now().UnixMilli() >= w.state.Expires || x.Method != "POST" || !ai.Allowed("", x.Method, x.Endpoint) {
		return nil
	}
	gen := w.generation
	return &ai.Trace{RequestID: s.RequestID, Alias: m.Alias, Provider: m.Provider, Content: w.state.Content, Save: func(entry ai.Attempt) {
		w.mu.Lock()
		defer w.mu.Unlock()
		if gen != w.generation || time.Now().UnixMilli() >= w.state.Expires {
			return
		}
		entries := w.state.Entries
		size := attemptSize(entry)
		keep := 0
		for _, old := range entries {
			size += attemptSize(old)
			if keep >= 49 || size > 8<<20 {
				break
			}
			keep++
		}
		w.state.Entries = append([]ai.Attempt{entry}, entries[:keep]...)
	}}
}

func (g *Resource) Debug(ctx context.Context, x DebugRequest) (response.Response[DebugResponse], error) {
	var empty response.Response[DebugResponse]
	if !auth.Allowed(ctx, auth.ManageUsers) || !auth.Allowed(ctx, auth.ReadAudit) {
		return empty, denied
	}
	if x.Enabled != nil {
		g.debug.changeMu.Lock()
		defer g.debug.changeMu.Unlock()
		if *x.Enabled && x.UserID == 0 {
			return empty, invalid
		}
		if !*x.Enabled {
			x.UserID = 0
			x.Content = false
		}
		if err := g.debugAudit(ctx, x); err != nil {
			return empty, failure{409, "请确认用户存在且可用，并检查审计记录是否可写"}
		}
		g.debug.reset(x.UserID, x.Content, 15*time.Minute)
	}
	return response.OK(g.debug.snapshot()), nil
}
