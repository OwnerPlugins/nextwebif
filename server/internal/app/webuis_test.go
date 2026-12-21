package app

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListeningPorts(t *testing.T) {
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	found := false
	for _, lp := range listeningPorts() {
		if lp.port == port {
			found = lp.proc != ""
		}
	}
	if !found {
		t.Fatalf("own listening port %d not found", port)
	}
}

func TestCamWebifConf(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "oscam.conf"), []byte("[global]\nhttpport = 1\n[webif]\nhttpport = +8443\nhttpuser = x\n[dvbapi]\nenabled=1\n"), 0o644)
	c := camWebifIn([]string{dir}, "oscam")
	if c.port != 8443 || !c.https {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(camWebifIn([]string{"/nope"}, "oscam").String(), "0") {
		t.Fatal()
	}
}
