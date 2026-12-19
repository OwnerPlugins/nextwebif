package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPackageInstall(t *testing.T) {
	s, _ := newTestServer(t)
	s.Cfg.Mock = true
	pkgDir = t.TempDir()
	h := s.Handler()
	nw := map[string]string{"X-NextWebif": "1"}
	if w := do(h, "POST", "/api/setup", `{"open":true}`, nw); w.Code != 200 && w.Code != 409 {
		t.Fatalf("setup: %d", w.Code)
	}

	// not an ipk
	if w := do(h, "POST", "/api/packages/install?name=evil.sh", "#!/bin/sh\nrm -rf /\n"+strings.Repeat("x", 100), nw); w.Code != 400 {
		t.Fatalf("wrong extension: %d", w.Code)
	}
	if w := do(h, "POST", "/api/packages/install?name=x.ipk", strings.Repeat("x", 200), nw); w.Code != 400 {
		t.Fatalf("not an archive: %d %s", w.Code, w.Body)
	}
	// without CSRF header
	if w := do(h, "POST", "/api/packages/install?name=x.ipk", "!<arch>\n"+strings.Repeat("x", 200), nil); w.Code != 403 {
		t.Fatalf("csrf: %d", w.Code)
	}

	w := do(h, "POST", "/api/packages/install?name=../../enigma2-plugin-test_1.0_all.ipk", "!<arch>\n"+strings.Repeat("x", 200), nw)
	if w.Code != 200 {
		t.Fatalf("install: %d %s", w.Code, w.Body)
	}
	var res struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &res)

	var j pkgJob
	for i := 0; i < 50; i++ {
		w = do(h, "GET", "/api/packages/jobs/"+res.ID, "", nil)
		json.Unmarshal(w.Body.Bytes(), &j)
		if j.State != "running" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if j.State != "ok" || !strings.Contains(j.Output, "Configuring") || j.File != "enigma2-plugin-test_1.0_all.ipk" {
		t.Fatalf("job: %+v", j)
	}
	w = do(h, "GET", "/api/packages/jobs", "", nil)
	if !strings.Contains(w.Body.String(), res.ID) {
		t.Fatalf("list: %s", w.Body)
	}
}
