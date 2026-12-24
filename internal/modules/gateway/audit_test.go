package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/cng1985/tokengo/internal/platform/config"
)

func TestAuditRollback(t *testing.T) {
	dir, _ := filepath.Abs("../../../configs")
	isolate(t)
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	cfg, e := config.Load([]string{"--config-dir", dir})
	if e != nil {
		t.Fatal(e)
	}
	g, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, _ := g.db.DB()
	defer db.Close()
	r := gin.New()
	g.Routes(r)
	var token string
	post := func(path, body string, status int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w
	}
	assertion := func(w *httptest.ResponseRecorder, outcome string) {
		id := w.Header().Get("X-Request-ID")
		var ev Event
		if id == "" || g.db.Where("request_id=?", id).First(&ev).Error != nil || ev.Outcome != outcome || strings.Contains(ev.Action, "private") {
			t.Fatalf("missing or unsafe audit %s", outcome)
		}
	}
	inject := func() {
		if e := g.db.Exec("CREATE TRIGGER reject_audit BEFORE INSERT ON events WHEN NEW.outcome='success' BEGIN SELECT RAISE(ABORT, 'test'); END").Error; e != nil {
			t.Fatal(e)
		}
	}
	inject()
	body := `{"email":"test@example.com","password":"private-password"}`
	assertion(post("/api/register", body, 409), "rollback")
	for _, table := range []string{"users", "tokens"} {
		var n int64
		if g.db.Table(table).Count(&n).Error != nil || n != 0 {
			t.Fatal("partial registration")
		}
	}
	if e := g.db.Exec("DROP TRIGGER reject_audit").Error; e != nil {
		t.Fatal(e)
	}
	w := post("/api/register", body, 200)
	var x AccountResponse
	if json.Unmarshal(w.Body.Bytes(), &x) != nil {
		t.Fatal("bad response")
	}
	token = x.Token
	assertion(post("/api/admin/users/1", `{"Disabled":true}`, 403), "denied")
	if e := g.db.Model(&User{}).Where("id=1").Update("admin", true).Error; e != nil {
		t.Fatal(e)
	}
	if e := g.db.Create(&User{Email: "peer@example.com"}).Error; e != nil {
		t.Fatal(e)
	}
	assertion(post("/api/admin/users/2", `{"Disabled":false}`, 200), "success")
	inject()
	assertion(post("/api/admin/users/2", `{"Disabled":true}`, 409), "rollback")
	var u User
	if g.db.First(&u, 2).Error != nil || u.Disabled {
		t.Fatal("status survived rollback")
	}
	if e := g.db.Model(&User{}).Where("id=1").Update("admin", false).Error; e != nil {
		t.Fatal(e)
	}
	assertion(post("/api/admin/users/2", `{"Disabled":true}`, 403), "denied")
}

// Never run destructive fixture tests against deployment databases.
func isolate(t *testing.T) {
	t.Helper()
	for _, k := range []string{"GITGO_DB_DSN", "GITGO_DB_PASSWORD", "GITGO_DB_CONFIG", "GITGO_DB_DRIVER", "APP_PROFILE", "APP_CONFIG_DIR", "APP_BASE_DIR", "APP_DATA_DIR", "LISTEN_ADDR"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Setenv(k, v)
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Chdir(t.TempDir())
}
