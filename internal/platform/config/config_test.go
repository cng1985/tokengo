package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProfiles(t *testing.T) {
	root, _ := filepath.Abs("../../..")
	t.Setenv("APP_PROFILE", "dev")
	t.Setenv("APP_SERVER_PORT", "8123")
	t.Setenv("APP_SERVER_REQUEST_TIMEOUT", "8s")
	t.Setenv("APP_SERVER_TRUSTED_PROXIES", `["127.0.0.1"]`)
	args := []string{"--base-dir", root, "--profile", "pro", "--data-dir", "state"}
	c, err := Load(args)
	if err != nil {
		t.Fatal(err)
	}
	if c.Logging.Level != "info" || c.Profile != "pro" || c.Server.Port != 8123 || c.Server.Request != 8*time.Second || len(c.Server.Proxies) != 1 || c.Database.SQLite.Path != filepath.Join(root, "state", "app.db") {
		t.Fatal("configuration precedence")
	}
	for _, k := range []string{"APP_SERVER_PORT", "APP_SERVER_TRUSTED_PROXIES", "APP_AUTH_ENABLED", "APP_SERVER_IDLE_TIMEOUT"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, "0")
			if _, e := Load(args); e == nil {
				t.Fatal("invalid setting accepted")
			}
		})
	}
	if _, err := Load([]string{"--profile", "production"}); err == nil {
		t.Fatal("unknown profile accepted")
	}
}
func TestStandaloneDatabase(t *testing.T) {
	dir := t.TempDir()
	base, e := os.ReadFile("../../../configs/application.yaml")
	if e != nil {
		t.Fatal(e)
	}
	write := func(name string, b []byte) {
		if e := os.WriteFile(filepath.Join(dir, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("application.yaml", base)
	write("db.yaml", []byte("database:\n  driver: sqlite\n  sqlite:\n    path: ':memory:'\n"))
	args := []string{"--config-dir", dir, "--profile="}
	t.Setenv("GITGO_DB_CONFIG", "db.yaml")
	c, e := Load(args)
	if e != nil || c.Database.SQLite.Path != ":memory:" || c.Database.Pool.MaxOpenConns != nil {
		t.Fatal("database config must replace defaults", e)
	}
	t.Setenv("GITGO_DB_DRIVER", "postgres")
	if _, e = Load(args); e == nil {
		t.Fatal("missing DSN accepted")
	}
	t.Setenv("GITGO_DB_DSN", "host=localhost")
	if _, e = Load(args); e != nil {
		t.Fatal(e)
	}
	write("application.yaml", append(base, []byte("unknown: true\n")...))
	if _, e = Load(args); e == nil {
		t.Fatal("unknown key accepted")
	}
}
