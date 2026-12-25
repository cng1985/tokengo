package gateway

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/config"
)

func TestGateway(t *testing.T) {
	dir, _ := filepath.Abs("../../../configs")
	isolate(t)
	t.Setenv("ADMIN_EMAIL", "boss@example.com")
	t.Setenv("ADMIN_PASSWORD", "temporary-for-test")
	cfg, e := config.Load([]string{"--config-dir", dir})
	if e != nil {
		t.Fatal(e)
	}
	g, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	sql, _ := g.db.DB()
	defer sql.Close()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	g.Routes(r)
	call := func(method, path, token, body string, status int) string {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "upstream-secret") {
			t.Fatalf("%s: got %d wanted %d or leaked secret", path, w.Code, status)
		}
		return w.Body.String()
	}
	field := func(data, k string) string {
		var x map[string]string
		if json.Unmarshal([]byte(data), &x) != nil || x[k] == "" {
			t.Fatal("missing " + k)
		}
		return x[k]
	}
	login := func(name string) string {
		return field(call("POST", "/api/register", "", `{"email":"`+name+`@example.com","password":"safe-password"}`, 200), "token")
	}
	a, b := login("alice"), login("bob")
	admin := field(call("POST", "/api/login", "", "{\"email\":\"boss@example.com\",\"password\":\"temporary-for-test\"}", 200), "token")
	issue := func(s string) string { return field(call("POST", "/api/keys", s, "{}", 200), "key") }
	key, other := issue(a), issue(b)
	call("GET", "/api/admin/users", a, "", 403)
	call("GET", "/api/me", key, "", 401)
	call("GET", "/v1/models", a, "", 401)
	call("POST", "/api/models", a, `{"Alias":"chat","Name":"real","Key":"upstream-secret","Provider":"OpenAI"}`, 200)
	call("GET", "/api/me", a, "", 200)
	call("DELETE", "/api/models/1", b, "", 409)
	if !strings.Contains(call("GET", "/v1/models", key, "", 200), `"id":"chat"`) {
		t.Fatal("alias missing")
	}
	call("POST", "/v1/chat/completions", other, `{"model":"chat"}`, 404)
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"model":"real"`) || r.Header.Get("Authorization") != "Bearer upstream-secret" {
			t.Error("wrong mapping")
		}
		switch r.URL.Path {
		case "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: first\n\n")
			w.(http.Flusher).Flush()
			select {
			case <-release:
			case <-time.After(3 * time.Second):
				t.Error("stream buffered")
			}
			io.WriteString(w, "data: [DONE]\n\n")
		case "/v1/responses":
			http.Error(w, "upstream-secret", 429)
		case "/v1/embeddings":
			io.WriteString(w, `{"data":[1]}`)
		default:
			t.Error("bad path")
		}
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL + "/v1"
	srv := httptest.NewServer(r)
	defer srv.Close()
	req, _ := http.NewRequest("POST", srv.URL+"/v1/chat/completions", strings.NewReader(`{"stream":true,"model":"chat"}`))
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	first, _ := rd.ReadString('\n')
	close(release)
	rest, _ := io.ReadAll(rd)
	if first != "data: first\n" || !strings.Contains(string(rest), "[DONE]") {
		t.Fatal("SSE broken")
	}
	call("POST", "/v1/responses", key, `{"model":"chat"}`, 429)
	if call("POST", "/v1/embeddings", key, `{"model":"chat"}`, 200) != `{"data":[1]}` {
		t.Fatal("body changed")
	}
	var tok Token
	g.db.Where("digest=?", digest(key)).First(&tok)
	call("DELETE", "/api/keys/"+fmt.Sprint(tok.ID), a, "", 200)
	call("GET", "/v1/models", key, "", 401)
	key = issue(a)
	call("POST", "/api/admin/users/2", admin, `{"Disabled":true}`, 200)
	call("GET", "/v1/models", key, "", 401)
	call("GET", "/api/admin/users?status=bad", admin, "", 400)
	call("GET", "/api/admin/users?status=disabled", b, "", 403)
	for query, want := range map[string]int{"status=disabled": 1, "status=active": 2, "status=active&q=alice": 0, "status=disabled&q=alice": 1, "q=alice": 1} {
		var result AccountListResponse
		raw := call("GET", "/api/admin/users?"+query, admin, "", 200)
		if json.Unmarshal([]byte(raw), &result) != nil || result.Summary.Total != 3 || result.Summary.Disabled != 1 || result.Total != int64(want) || len(result.Users) != want {
			t.Errorf("invalid account summary or filter for %s", query)
		}
	}
	call("GET", "/api/me", a, "", 401)
	call("POST", "/api/admin/users/2", admin, `{"Disabled":false}`, 200)
	call("GET", "/api/me", a, "", 401)
	call("GET", "/v1/models", key, "", 200)
	call("POST", "/api/admin/users/1", admin, `{"Disabled":true}`, 409)
	call("POST", "/api/register", "", `{"email":"ALICE@example.com","password":"safe-password"}`, 409)
	call("POST", "/api/login", "", `{"email":"alice@example.com","password":"wrong-password"}`, 401)
	call("POST", "/api/login", "", `{"email":"alice@example.com","password":"safe-password","admin":true}`, 401)
	a = field(call("POST", "/api/login", "", `{"email":"alice@example.com","password":"safe-password"}`, 200), "token")
	call("POST", "/api/models", b, `{"ID":1,"Name":"other","Alias":"chat","Provider":"OpenAI","Key":"other"}`, 409)
	call("POST", "/api/models", a, `{"ID":1,"Name":"other","Alias":"chat","Provider":"Qwen"}`, 409)
	call("POST", "/api/models", a, `{"Name":"other","Alias":"chat","Provider":"OpenAI","Key":"other"}`, 409)
	call("POST", "/api/models", a, `{"ID":1,"Name":"real","Alias":"renamed","Provider":"OpenAI"}`, 200)
	call("POST", "/v1/embeddings", key, `{"model":"chat"}`, 404)
	call("POST", "/v1/embeddings", key, `{"model":"renamed"}`, 200)
	call("POST", "/v1/responses", key, `{"model":null}`, 400)
	call("POST", "/api/logout", a, "{}", 200)
	call("GET", "/api/me", a, "", 401)
	if err := sql.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	db, err := restarted.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	restarted.providers["OpenAI"] = up.URL + "/v1"
	router := gin.New()
	restarted.Routes(router)
	t.Run("parallel requests after restart", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 16; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				req := httptest.NewRequest("POST", "/v1/embeddings", strings.NewReader(`{"model":"renamed","input":"hello"}`))
				req.Header.Set("Authorization", "Bearer "+key)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, req)
				if w.Code != 200 || w.Body.String() != `{"data":[1]}` {
					t.Errorf("unexpected response: %d", w.Code)
				}
			}()
		}
		wg.Wait()
	})
}
