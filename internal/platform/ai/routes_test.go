package ai

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestOperations(t *testing.T) {
	id := regexp.MustCompile(`\{[^}]+\}`)
	lines := strings.Split(strings.TrimSpace(operations), "\n")
	if len(lines) != 430 {
		t.Fatalf("review changed API inventory: %d", len(lines))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock" {
			t.Error("missing upstream authentication")
		}
		w.Header().Set("Operation", r.Method+" "+r.URL.Path)
		w.WriteHeader(204)
	}))
	defer server.Close()
	for _, line := range lines {
		method, path, _ := strings.Cut(line, " ")
		path = id.ReplaceAllString(path, "id_123")
		res, _, err := Send(t.Context(), server.Client(), Request{BaseURL: server.URL, Method: method, Endpoint: path, Key: []byte("mock")})
		if err != nil {
			t.Fatal(line, err)
		}
		res.Body.Close()
		if res.Header.Get("Operation") != method+" "+path || !Allowed("management", method, path) {
			t.Error(line)
		}
	}
	for _, p := range []string{"/files/..", "/files/%2F", "/files//content", "//localhost", "/files/user?query", "/files/abc#x", "/files/a/b", "/files/.", "/files/a\\b"} {
		if Supported("GET", p) {
			t.Error(p)
		}
	}
	if Allowed("project", "DELETE", "/organization/users/abc") || Allowed("project", "POST", "/vaults") || Allowed("", "GET", "/files") || Allowed("", "DELETE", "/models/foo") {
		t.Error("unexpected authority")
	}
}

func TestWindowsRouteList(t *testing.T) {
	const crlf = "GET /models\r\nPOST /chat/completions\r\nPOST /responses\r\n"
	if normalizeOperations(crlf) != "GET /models\nPOST /chat/completions\nPOST /responses" {
		t.Fatal("Windows line endings changed route names")
	}
	if !Allowed("", "POST", "/chat/completions") || !Allowed("", "GET", "/models") {
		t.Fatal("ordinary user cannot use chat or discover models")
	}
}
