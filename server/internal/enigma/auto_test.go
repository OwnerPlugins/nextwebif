package enigma

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/bouquet"
)

// fakeBridge answers like the Python plugin: /ping ok, /status internal
// error, /zap user error, /volume ok.
func fakeBridge(t *testing.T) string {
	sock := filepath.Join(t.TempDir(), "b.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true,"data":{"bridge":1}}`)) })
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"internal":true,"error":"AttributeError: x"}`))
	})
	mux.HandleFunc("/zap", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":false,"error":"Timer-Konflikt"}`)) })
	mux.HandleFunc("/epg/now", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond) // enigma2 main thread busy
		w.Write([]byte(`{"ok":true,"data":[]}`))
	})
	mux.HandleFunc("/volume", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true,"data":true}`)) })
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return sock
}

func TestAutoFallback(t *testing.T) {
	dir := t.TempDir()
	bouquet.WriteDemoSettings(dir)
	mock := NewMock(bouquet.NewStore(dir, dir+"/bak"))
	ctx := context.Background()

	a := NewAuto(NewBridge(fakeBridge(t)), mock)
	if a.Name() != "bridge" {
		t.Fatalf("name %s", a.Name())
	}
	// internal bridge error → answer comes from the fallback
	st, err := a.Status(ctx)
	if err != nil || st.ServiceName == "" {
		t.Fatalf("fallback status: %v %+v", err, st)
	}
	// user error is passed through, not retried on the fallback
	if err := a.Zap(ctx, "x"); err == nil || err.Error() != "Timer-Konflikt" {
		t.Fatalf("user error: %v", err)
	}
	if err := a.Volume(ctx, "up"); err != nil {
		t.Fatal(err)
	}

	// busy enigma2: timeout → ErrBusy, no fallback, bridge stays up
	c1, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	_, err = a.EPGNow(c1, "x")
	cancel()
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("busy: %v", err)
	}
	if a.Name() != "bridge" {
		t.Fatal("bridge marked down after a timeout")
	}

	// no bridge at all → fallback for everything
	b := NewAuto(NewBridge(filepath.Join(dir, "missing.sock")), mock)
	if b.Name() != "openwebif" {
		t.Fatalf("name without bridge: %s", b.Name())
	}
	if _, err := b.Status(ctx); err != nil {
		t.Fatal(err)
	}
	// bridge-only mode without bridge → clear error
	c := NewAuto(NewBridge(filepath.Join(dir, "missing.sock")), nil)
	if _, err := c.Status(ctx); err == nil {
		t.Fatal("expected error")
	}
}
