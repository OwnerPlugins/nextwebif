package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamRelay(t *testing.T) {
	s, _ := newTestServer(t)
	dir := t.TempDir()
	s.Cfg.SettingsDir = dir
	s.Cfg.Stream.Port = 8001
	os.WriteFile(filepath.Join(dir, "whitelist_streamrelay"), []byte("1:0:19:2B66:3F3:1:C00000:0:0:0:\n#x\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "settings"), []byte("config.misc.softcam_streamrelay_port=18000\n"), 0o644)

	enc := "1:0:19:2b66:3f3:1:c00000:0:0:0:Sky Cinema"
	if host, port, ok := s.streamRelay(enc); !ok || host != "127.0.0.1" || port != 18000 {
		t.Fatalf("relay: %v %v %v", host, port, ok)
	}
	if _, _, ok := s.streamRelay("1:0:19:283D:3FB:1:C00000:0:0:0:"); ok {
		t.Fatal("free service must not use the relay")
	}
	if u := s.upstream(enc, 8001); u != "http://127.0.0.1:18000/1:0:19:2B66:3F3:1:C00000:0:0:0:" {
		t.Fatalf("upstream: %s", u)
	}
	if u := s.upstream(enc, 8002); strings.Contains(u, "18000") {
		t.Fatalf("transcoding must not go to the relay: %s", u)
	}
	h := s.Handler()
	do(h, "POST", "/api/setup", `{"open":true}`, map[string]string{"X-NextWebif": "1"})
	w := do(h, "GET", "/web/stream.m3u?ref=1:0:19:2B66:3F3:1:C00000:0:0:0:", "", nil)
	if !strings.Contains(w.Body.String(), ":18000/1:0:19:2B66:3F3:1:C00000:0:0:0:") || strings.Contains(w.Body.String(), "127.0.0.1") {
		t.Fatalf("m3u: %s", w.Body)
	}
}
