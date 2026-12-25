package gateway

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/cng1985/tokengo/internal/modules/usage"
	"github.com/cng1985/tokengo/internal/platform/ai"
	"github.com/cng1985/tokengo/internal/platform/domain"
)

type capabilityCache struct {
	mu      sync.Mutex
	entries map[string]*capability
}
type capability struct {
	done    chan struct{}
	expires time.Time
	ok      bool
}

// Coalesce concurrent checks without retaining credentials or holding the lock during I/O.
func (c *capabilityCache) check(ctx context.Context, id string, probe func() bool) bool {
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]*capability)
	}
	now := time.Now()
	for k, v := range c.entries {
		if !v.expires.IsZero() && now.After(v.expires) {
			delete(c.entries, k)
		}
	}
	if v := c.entries[id]; v != nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-v.done:
			return v.ok
		}
	}
	if len(c.entries) >= 2048 {
		c.mu.Unlock()
		return false
	}
	v := &capability{done: make(chan struct{})}
	c.entries[id] = v
	c.mu.Unlock()
	ok := probe()
	c.mu.Lock()
	defer c.mu.Unlock()
	v.ok = ok
	ttl := time.Minute
	if ok {
		ttl = time.Hour
	}
	v.expires = time.Now().Add(ttl)
	if ctx.Err() != nil {
		delete(c.entries, id)
	}
	close(v.done)
	return ok
}

func (g *Resource) checkResponses(ctx context.Context, m Model, r ai.Request) bool {
	scope := domain.From(ctx)
	h := make(http.Header)
	for _, k := range []string{"OpenAI-Project", "OpenAI-Organization", "OpenAI-Beta"} {
		h[http.CanonicalHeaderKey(k)] = r.Headers.Values(k)
	}
	partition, _ := json.Marshal([]any{scope.ActorID, r.BaseURL, r.Model, digest(string(r.Key)), h})
	return g.capabilities.check(ctx, digest(string(partition)), func() bool {
		scope.RequestID = random()[:32]
		probeCtx, cancel := context.WithTimeout(domain.With(ctx, scope), 20*time.Second)
		defer cancel()
		model, _ := json.Marshal(m.Alias)
		body := map[string]json.RawMessage{"model": model}
		endpoint := toolProbe("responses_tools", body)
		probe := ProxyRequest{Method: "POST", Endpoint: endpoint, Body: body}
		res, _, err := ai.Send(probeCtx, g.client, ai.Request{Endpoint: endpoint, Model: r.Model, BaseURL: r.BaseURL, Key: r.Key, Body: body, Headers: h,
			Trace: g.debug.trace(probeCtx, m, probe), PersonalTrace: g.personal.trace(probeCtx, m, probe)})
		var obs usage.Observer
		ok := false
		if err == nil {
			defer res.Body.Close()
			if res.StatusCode == 200 {
				raw, e := io.ReadAll(io.LimitReader(res.Body, 2<<20))
				obs.Feed(raw)
				obs.Finish()
				ok = e == nil && !obs.Failed && validToolProbe(endpoint, raw)
			}
		}
		write, stop := context.WithTimeout(context.WithoutCancel(probeCtx), 3*time.Second)
		defer stop()
		if _, e := usage.New(g.db).Record(write, usage.UsageRequest{Alias: m.Alias, Provider: m.Provider, Origin: "test", Counts: obs.Counts, Failed: !ok}); e != nil {
			slog.Error("probe usage write failed", "request_id", scope.RequestID)
		}
		return ok
	})
}
