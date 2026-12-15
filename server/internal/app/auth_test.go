package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/denuemaster/nextwebif/server/internal/bouquet"
	"github.com/denuemaster/nextwebif/server/internal/enigma"
)

func newTestServer(t *testing.T) (*Server, string) {
	dir := t.TempDir()
	cfg, err := LoadConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	bouquet.WriteDemoSettings(filepath.Join(dir, "e2"))
	store := bouquet.NewStore(filepath.Join(dir, "e2"), filepath.Join(dir, "bak"))
	return New(cfg, enigma.NewMock(store), store), dir
}

func do(h http.Handler, method, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSetupAndCSRF(t *testing.T) {
	s, dir := newTestServer(t)
	h := s.Handler()
	nw := map[string]string{"X-NextWebif": "1"}

	// fresh install: everything but the setup endpoints is locked
	if w := do(h, "GET", "/api/status", "", nil); w.Code != 403 || !strings.Contains(w.Body.String(), "setup") {
		t.Fatalf("expected setup lock, got %d %s", w.Code, w.Body)
	}
	// writes without our header are rejected (CSRF)
	if w := do(h, "POST", "/api/setup", `{"password":"geheim123"}`, nil); w.Code != 403 {
		t.Fatalf("csrf: %d", w.Code)
	}
	if w := do(h, "POST", "/api/setup", `{"password":"geheim123"}`, map[string]string{"X-NextWebif": "1", "Origin": "http://evil.example"}); w.Code != 403 {
		t.Fatalf("csrf origin: %d", w.Code)
	}
	if w := do(h, "POST", "/api/setup", `{"password":"kurz"}`, nw); w.Code != 400 {
		t.Fatalf("short pw: %d", w.Code)
	}
	w := do(h, "POST", "/api/setup", `{"password":"geheim123"}`, nw)
	if w.Code != 200 {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	cookie := w.Result().Cookies()[0]
	if w := do(h, "POST", "/api/setup", `{"open":true}`, nw); w.Code != 409 {
		t.Fatalf("second setup must fail: %d", w.Code)
	}
	if w := do(h, "GET", "/api/status", "", nil); w.Code != 401 {
		t.Fatalf("no session: %d", w.Code)
	}
	if w := do(h, "GET", "/api/status", "", nil, cookie); w.Code != 200 {
		t.Fatalf("with session: %d %s", w.Code, w.Body)
	}

	// restart: password and secret must survive
	cfg2, _ := LoadConfig(filepath.Join(dir, "config.json"))
	s2 := New(cfg2, s.E2, s.Store)
	if w := do(s2.Handler(), "POST", "/api/login", `{"password":"geheim123"}`, nw); w.Code != 200 {
		t.Fatalf("login after restart: %d %s", w.Code, w.Body)
	}
	if w := do(s2.Handler(), "GET", "/api/status", "", nil, cookie); w.Code != 200 {
		t.Fatalf("old cookie after restart: %d", w.Code)
	}
}
