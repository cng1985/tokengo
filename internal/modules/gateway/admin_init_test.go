package gateway

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cng1985/tokengo/internal/platform/config"
)

func adminFixture(t *testing.T) *config.Settings {
	t.Helper()
	dir, err := filepath.Abs("../../../configs")
	if err != nil {
		t.Fatal(err)
	}
	isolate(t)
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	cfg, e := config.Load([]string{"--config-dir", dir, "--data-dir", "custom"})
	if e != nil {
		t.Fatal(e)
	}
	return cfg
}
func openFixture(t *testing.T, cfg *config.Settings) *Gateway {
	t.Helper()
	g, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, _ := g.db.DB()
	t.Cleanup(func() { db.Close() })
	return g
}
func TestAdminFirstRun(t *testing.T) {
	cfg := adminFixture(t)
	g := openFixture(t, cfg)
	path := filepath.Join(cfg.Data, "password.txt")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pw := strings.TrimSpace(string(b))
	if len(pw) < 20 || strings.ContainsAny(pw, " \r\n") {
		t.Fatal("invalid initial password format")
	}
	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatal("unexpected password file permissions")
	}
	req := AccountRequest{Email: "admin", Password: pw, Admin: true}
	ctx := context.Background()
	if _, e := g.SignIn(ctx, req); e != nil {
		t.Fatal(e)
	}
	if _, e := g.SignIn(ctx, AccountRequest{Email: "admin", Password: pw, Register: true}); e == nil {
		t.Fatal("reserved username registered")
	}
	db, _ := g.db.DB()
	db.Close()
	g = openFixture(t, cfg)
	if again, e := os.ReadFile(path); e != nil || string(again) != string(b) {
		t.Fatal("startup changed password file")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	db, _ = g.db.DB()
	db.Close()
	g = openFixture(t, cfg)
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("deleted password file was recreated")
	}
	if _, e := g.SignIn(ctx, req); e != nil {
		t.Fatal(e)
	}
	db, _ = g.db.DB()
	db.Close()
	t.Setenv("ADMIN_PASSWORD", "replacement-password")
	if e := ResetAdmin(cfg); e != nil {
		t.Fatal(e)
	}
	t.Setenv("ADMIN_PASSWORD", "")
	g = openFixture(t, cfg)
	if _, e := g.SignIn(ctx, req); e == nil {
		t.Fatal("old password accepted")
	}
	req.Password = "replacement-password"
	if _, e := g.SignIn(ctx, req); e != nil {
		t.Fatal(e)
	}
}
func TestAdminExistingAccount(t *testing.T) {
	cfg := adminFixture(t)
	t.Setenv("ADMIN_EMAIL", "owner@example.com")
	t.Setenv("ADMIN_PASSWORD", "fixture-password")
	g := openFixture(t, cfg)
	db, _ := g.db.DB()
	db.Close()
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	g = openFixture(t, cfg)
	if _, e := g.SignIn(context.Background(), AccountRequest{Email: "owner@example.com", Password: "fixture-password", Admin: true}); e != nil {
		t.Fatal(e)
	}
	var n int64
	if g.db.Model(&User{}).Count(&n).Error != nil || n != 1 {
		t.Fatal("unexpected administrator created")
	}
	if _, e := os.Stat(filepath.Join(cfg.Data, "password.txt")); !os.IsNotExist(e) {
		t.Fatal("custom credentials written to disk")
	}
}
func TestAdminFileConflict(t *testing.T) {
	cfg := adminFixture(t)
	if e := os.MkdirAll(cfg.Data, 0700); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(cfg.Data, "password.txt")
	if e := os.WriteFile(path, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := New(cfg); e == nil {
		t.Fatal("conflicting file accepted")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "existing" {
		t.Fatal("overwrote file")
	}
	if e := os.Rename(path, path+".old"); e != nil {
		t.Fatal(e)
	}
	openFixture(t, cfg)
	if _, e := os.Stat(path); e != nil {
		t.Fatal("admin creation was not rolled back")
	}
}
