package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestOpenAIProtocols(t *testing.T) {
	r, g := chatFixture(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture-key" || r.Header.Get("Cookie") != "" || r.Header.Get("X-TokenGo-Model") != "" {
			t.Error("credential boundary")
		}
		switch r.URL.Path {
		case "/realtime", "/responses":
			if r.URL.Path == "/realtime" && r.URL.Query().Get("model") != "real-model" {
				t.Error("query alias")
			}
			ws, e := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if e != nil {
				t.Error(e)
				return
			}
			defer ws.Close()
			_, b, e := ws.ReadMessage()
			if e != nil || !bytes.Contains(b, []byte(`"model":"real-model"`)) {
				t.Error("frame alias")
			}
			ws.WriteMessage(1, []byte(`{"type":"response.completed","response":{"usage":{"total_tokens":12}}}`))
		case "/audio/transcriptions":
			if r.FormValue("model") != "real-model" || len(r.MultipartForm.Value["fields[]"]) != 2 {
				t.Error("multipart fields")
			}
			f, h, e := r.FormFile("file")
			if e != nil {
				t.Error(e)
				return
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if h.Filename != "a.wav" || string(b) != "\x00\xff" {
				t.Error("file data")
			}
			io.WriteString(w, `{"text":"ok"}`)
		case "/files/file-1/content":
			if r.Header.Get("Range") != "bytes=1-2" || r.URL.RawQuery != "a=1&a=2" {
				t.Error("range or query")
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Range", "bytes 1-2/4")
			w.Header().Set("Set-Cookie", "bad=1")
			w.WriteHeader(206)
			w.Write([]byte{0, 255})
		case "/files/file-1":
			if r.Method != "DELETE" {
				t.Error("method")
			}
			w.WriteHeader(204)
		case "/realtime/client_secrets":
			b, _ := io.ReadAll(r.Body)
			if string(b) != `{"session":{"model":"real-model"}}` {
				t.Error("session alias")
			}
		case "/organization/users":
			if r.Header.Get("OpenAI-Beta") != "test" {
				t.Error("beta")
			}
		default:
			t.Errorf("unexpected upstream %s", r.URL.Path)
		}
	}))
	defer up.Close()
	g.providers["OpenAI"] = up.URL
	call := func(method, path, key, body, typ, alias string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Cookie", "private=1")
		req.Header.Set("Range", "bytes=1-2")
		req.Header.Set("OpenAI-Beta", "test")
		req.Header.Set("Content-Type", typ)
		req.Header.Set("X-TokenGo-Model", alias)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %d want %d", path, w.Code, want)
		}
		return w
	}
	var account AccountResponse
	json.Unmarshal(call("POST", "/api/register", "", `{"email":"protocol@example.com","password":"fixture-password"}`, "", "", 200).Body.Bytes(), &account)
	save := func(alias string) {
		call("POST", "/api/models", account.Token, `{"Alias":"`+alias+`","Name":"real-model","Provider":"OpenAI","Key":"fixture-key"}`, "", "", 200)
	}
	save("chat")
	issue := func(scope string) string {
		var token TokenResponse
		json.Unmarshal(call("POST", "/api/keys", account.Token, `{"scope":"`+scope+`"}`, "", "", 200).Body.Bytes(), &token)
		return token.Key
	}
	key, project, admin := issue(""), issue("project"), issue("management")
	call("GET", "/v1/models/chat", key, "", "", "", 200)
	call("GET", "/v1/files", key, "", "", "", 403)
	call("GET", "/v1/files", "sk-tg-p-"+strings.TrimPrefix(key, "sk-tg-"), "", "", "", 401)
	call("GET", "/v1/organization/users", project, "", "", "", 403)
	call("GET", "/v1/organization/users", admin, "", "", "", 200)
	call("DELETE", "/v1/files/file-1", project, "", "", "", 204)
	call("POST", "/v1/realtime/client_secrets", project, `{"session":{"model":"chat"}}`, "", "", 200)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mw.WriteField("model", "chat")
	mw.WriteField("fields[]", "a")
	mw.WriteField("fields[]", "b")
	f, _ := mw.CreateFormFile("file", "a.wav")
	f.Write([]byte{0, 255})
	mw.Close()
	call("POST", "/v1/audio/transcriptions", key, body.String(), mw.FormDataContentType(), "", 200)
	server := httptest.NewServer(r)
	defer server.Close()
	for _, path := range []string{"/realtime?model=chat", "/responses"} {
		ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/v1"+path, http.Header{"Authorization": {"Bearer " + project}})
		if err != nil {
			t.Fatal(err)
		}
		ws.SetReadDeadline(time.Now().Add(3 * time.Second))
		ws.WriteMessage(1, []byte(`{"type":"response.create","model":"chat"}`))
		_, b, err := ws.ReadMessage()
		ws.Close()
		if err != nil || !bytes.Contains(b, []byte("completed")) {
			t.Fatal("socket response", err)
		}
	}
	save("other")
	call("GET", "/v1/files", project, "", "", "", 400)
	call("POST", "/v1/images/generations", key, `{"model":"chat"}`, "", "other", 400)
	w := call("GET", "/v1/files/file-1/content?a=1&a=2", project, "", "", "chat", 206)
	if w.Body.String() != "\x00\xff" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Content-Range") != "bytes 1-2/4" {
		t.Error("download")
	}
}
