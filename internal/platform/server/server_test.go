package server

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestNavigation(t *testing.T) {
	r := gin.New()
	site := func(s string) fstest.MapFS { return fstest.MapFS{"dist/index.html": {Data: []byte(s)}} }
	Fallback(r, site("user"), site("admin"))
	for _, x := range []struct {
		path, method, body string
		code               int
	}{
		{"/admin/login", "GET", "admin", 200}, {"/administrator", "GET", "user", 200}, {"/models", "GET", "user", 200}, {"/api", "GET", "", 404}, {"/v1/models", "GET", "", 404}, {"/api/users", "PUT", "", 404}, {"/admin/assets/x.js", "GET", "", 404}, {"/health/unavailable", "GET", "", 404}, {"/models", "POST", "", 404}} {
		req := httptest.NewRequest(x.method, x.path, nil)
		req.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != x.code || x.code == 200 && w.Body.String() != x.body {
			t.Errorf("%s %d %q", x.path, w.Code, w.Body.String())
		}
	}
}
