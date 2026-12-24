package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cng1985/tokengo/internal/platform/domain"
)

func TestCatalog(t *testing.T) {
	r, g := chatFixture(t)
	call := func(token, method, path, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "catalog-secret") {
			t.Fatalf("%s: %d expected %d or secret leaked", path, w.Code, status)
		}
		return w.Body.Bytes()
	}
	account := func(user string) string {
		var a AccountResponse
		json.Unmarshal(call("", "POST", "register", fmt.Sprintf(`{"email":"%s@example.org","password":"fixture-password"}`, user), 200), &a)
		return a.Token
	}
	a, b := account("alice"), account("bob")
	read := func() ProfileResponse {
		var p ProfileResponse
		if e := json.Unmarshal(call(a, "GET", "me", "", 200), &p); e != nil {
			t.Fatal(e)
		}
		return p
	}
	call(a, "POST", "catalog/suppliers", `{"Provider":"OpenAI","Label":"团队","Key":"catalog-secret"}`, 200)
	call(a, "POST", "catalog/suppliers", `{"Provider":"OpenAI","Label":"备用","Key":"secondary"}`, 200)
	call(a, "POST", "catalog/unified", `{"Alias":"chat","WindowSize":128000,"SupplierID":1,"Name":"real"}`, 200)
	call(a, "POST", "catalog/unified", `{"Alias":"vector","SupplierID":1}`, 200)
	call(a, "POST", "catalog/unified", `{"Alias":"unbound"}`, 200)
	call(b, "POST", "catalog/unified", `{"Alias":"attack","SupplierID":1}`, 409)
	call(b, "POST", "catalog/suppliers", `{"ID":1,"Provider":"OpenAI","Label":"bad","Key":"bad"}`, 409)
	call(b, "POST", "catalog/bindings", `{"ModelID":1,"SupplierID":2,"Name":"bad"}`, 409)
	call(b, "DELETE", "bindings/1", "", 409)
	call(b, "DELETE", "unified/1", "", 409)
	var outsider ProfileResponse
	json.Unmarshal(call(b, "GET", "me", "", 200), &outsider)
	if len(outsider.Catalog.Unified) != 0 || len(outsider.Catalog.Suppliers) != 0 {
		t.Fatal("cross-tenant access or partial create")
	}
	p := read()
	if len(p.Models) != 2 || p.Models[1].Name != "vector" || len(p.Catalog.Unified) != 3 || p.Catalog.Unified[0].WindowSize != 128000 || len(p.Catalog.Bindings) != 2 {
		t.Fatal("unexpected catalog")
	}
	call(a, "POST", "catalog/suppliers", `{"ID":1,"Label":"团队","Provider":"OpenAI","Key":"rotated"}`, 200)
	call(a, "POST", "catalog/suppliers", `{"ID":1,"Label":"团队","Provider":"OpenAI"}`, 200)
	ctx := domain.With(context.Background(), domain.Scope{ActorID: p.User.ID})
	for _, alias := range []string{"chat", "vector"} {
		_, key, e := g.resolve(ctx, &ProxyRequest{Alias: alias})
		if e != nil || string(key) != "rotated" {
			t.Fatal("shared credential not rotated")
		}
	}
	bind := `{"ModelID":1,"SupplierID":2,"Name":"backup","Priority":5}`
	call(a, "POST", "catalog/bindings", bind, 200)
	call(a, "POST", "catalog/bindings", bind, 409)
	if p = read(); len(p.Models) != 2 || p.Models[0].Name != "backup" {
		t.Fatal("priority/deduplication")
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data struct{ Model string }
		json.NewDecoder(r.Body).Decode(&data)
		if r.Header.Get("Authorization") != "Bearer rotated" || data.Model != "real" {
			t.Error("probe went to default provider")
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL
	call(a, "POST", "models/test", `{"Model":"chat","BindingID":1}`, 200)
	call(a, "POST", "models/test", `{"Model":"chat","BindingID":2}`, 404)
	call(a, "POST", "catalog/bindings", `{"ID":3,"ModelID":1,"SupplierID":2,"Name":"backup","Disabled":true}`, 200)
	if read().Models[0].Name != "real" {
		t.Fatal("disabled binding")
	}
	call(a, "POST", "catalog/unified", `{"ID":1,"Alias":"chat","Disabled":true}`, 200)
	if len(read().Models) != 1 {
		t.Fatal("disabled model")
	}
	call(a, "POST", "catalog/suppliers", `{"ID":1,"Provider":"OpenAI","Label":"团队","Disabled":true}`, 200)
	if len(read().Models) != 0 {
		t.Fatal("disabled supplier")
	}
	call(a, "DELETE", "suppliers/1", "", 409)
	call(a, "DELETE", "unified/1", "", 200)
	if len(read().Catalog.Bindings) != 1 {
		t.Fatal("orphaned links")
	}
	call(a, "DELETE", "bindings/2", "", 200)
	call(a, "DELETE", "suppliers/1", "", 200)
}

func TestMigrateCatalog(t *testing.T) {
	_, g := chatFixture(t)
	for i, uid := range []uint{1, 1, 1, 2} {
		key := "shared"
		if i == 2 {
			key = "different"
		}
		row := Model{UserID: uid, Provider: "OpenAI", Name: "model", Alias: fmt.Sprintf("m%d", i), Secret: g.box.Seal(nil, nil, []byte(key), []byte("OpenAI"))}
		if e := g.db.Create(&row).Error; e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 2; i++ {
		if e := g.migrateCatalog(t.Context()); e != nil {
			t.Fatal(e)
		}
		var n int64
		if g.db.Model(&Supplier{}).Count(&n).Error != nil || n != 3 {
			t.Fatal("wrong credential groups")
		}
		if g.db.Model(&Binding{}).Count(&n).Error != nil || n != 4 {
			t.Fatal("missing mappings")
		}
		if g.db.Model(&Model{}).Where("secret IS NOT NULL").Count(&n).Error != nil || n != 0 {
			t.Fatal("old secrets remain")
		}
	}
}
