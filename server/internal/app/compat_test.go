package app

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCompatEndpoints requests what vuplusTV, Kodi and dreamDroid ask for and
// checks that every XML answer is well-formed and every JSON answer parses.
func TestCompatEndpoints(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Handler()
	do(h, "POST", "/api/setup", `{"open":true}`, map[string]string{"X-NextWebif": "1"})
	var bqs []struct{ Ref string }
	json.Unmarshal(do(h, "GET", "/api/bouquets", "", map[string]string{"X-NextWebif": "1"}).Body.Bytes(), &bqs)
	if len(bqs) == 0 {
		t.Fatal("no bouquets")
	}
	favRef := bqs[0].Ref
	now := strconv.FormatInt(time.Now().Unix(), 10)
	q := url.QueryEscape
	paths := []string{
		"deviceinfo", "about", "getcurrent", "getservices", "getservices?sRef=" + q(favRef),
		"getallservices", "epgnow?bRef=" + q(favRef), "epgnext?bRef=" + q(favRef), "epgnownext?bRef=" + q(favRef),
		"epgmulti?bRef=" + q(favRef) + "&time=" + now + "&endTime=120", "epgbouquet?bRef=" + q(favRef),
		"epgservice?sRef=1:0:19:283D:3FB:1:C00000:0:0:0:", "epgsearch?search=Tatort", "timerlist", "movielist",
		"getlocations", "getcurrlocation", "gettags", "powerstate", "vol", "vol?set=up", "tunersignal", "signal",
		"currenttime", "session", "settings", "zap?sRef=1:0:19:283D:3FB:1:C00000:0:0:0:", "remotecontrol?command=352",
		"message?text=Hallo&type=1&timeout=5", "servicelistplayable?sRef=" + q(favRef), "sleeptimer",
	}
	for _, p := range paths {
		w := do(h, "GET", "/web/"+p, "", nil)
		if w.Code != 200 {
			t.Fatalf("/web/%s: %d %s", p, w.Code, w.Body)
		}
		d := xml.NewDecoder(strings.NewReader(w.Body.String()))
		for {
			_, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("/web/%s: invalid XML: %v\n%s", p, err, w.Body)
			}
		}
		if strings.Contains(w.Body.String(), "<e2state>False</e2state>") {
			t.Errorf("/web/%s: %s", p, w.Body)
		}
		w = do(h, "GET", "/api/"+p, "", nil)
		var v map[string]any
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("/api/%s: %d %s", p, w.Code, w.Body)
		}
		if r, ok := v["result"]; ok && r != true {
			t.Errorf("/api/%s: %s", p, w.Body)
		}
	}

	w := do(h, "GET", "/web/getservices?sRef="+q(favRef), "", nil)
	if strings.Count(w.Body.String(), "<e2service>") < 3 {
		t.Fatalf("services: %s", w.Body)
	}
	w = do(h, "GET", "/web/deviceinfo", "", nil)
	if !strings.Contains(w.Body.String(), "<e2webifversion>OWIF") {
		t.Fatal("webif version must look like OpenWebif for Kodi")
	}
	w = do(h, "GET", "/web/stream.m3u?ref=1:0:19:283D:3FB:1:C00000:0:0:0:&name=ZDF", "", nil)
	if !strings.Contains(w.Body.String(), ":8001/1:0:19:283D:3FB:1:C00000:0:0:0:") {
		t.Fatalf("m3u: %s", w.Body)
	}
	w = do(h, "GET", "/web/services.m3u?bRef="+q(favRef), "", nil)
	if strings.Count(w.Body.String(), "#EXTINF") < 3 {
		t.Fatalf("services m3u: %s", w.Body)
	}
	// unknown endpoints are answered and recorded
	do(h, "GET", "/web/mediaplayerlist", "", nil)
	if w := do(h, "GET", "/api/compat/log", "", map[string]string{"X-NextWebif": "1"}); !strings.Contains(w.Body.String(), "mediaplayerlist") {
		t.Fatalf("log: %d %s", w.Code, w.Body)
	}
}

func TestCompatDoesNotShadowOwnAPI(t *testing.T) {
	s, _ := newTestServer(t)
	h := s.Handler()
	nw := map[string]string{"X-NextWebif": "1"}
	do(h, "POST", "/api/setup", `{"open":true}`, nw)
	// our UI's settings list is an array, OpenWebif's an object
	w := do(h, "GET", "/api/settings", "", nw)
	if !strings.HasPrefix(strings.TrimSpace(w.Body.String()), "[") {
		t.Fatalf("own /api/settings hijacked: %s", w.Body)
	}
	w = do(h, "POST", "/api/zap", `{"ref":"1:0:19:283D:3FB:1:C00000:0:0:0:"}`, nw)
	if w.Code != 200 || strings.Contains(w.Body.String(), "Active service") {
		t.Fatalf("own zap: %d %s", w.Code, w.Body)
	}
}

func TestCompatAuth(t *testing.T) {
	s, _ := newTestServer(t)
	s.Cfg.SessionSecret = "x"
	s.Cfg.Password = hashPassword("x", "geheim1")
	h := s.Handler()
	if w := do(h, "GET", "/web/deviceinfo", "", nil); w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("no auth: %d", w.Code)
	}
	r, _ := http.NewRequest("GET", "/web/deviceinfo", nil)
	r.SetBasicAuth("root", "falsch")
	rw := &recorder{h: http.Header{}}
	h.ServeHTTP(rw, r)
	if rw.code != 401 {
		t.Fatalf("wrong password: %d", rw.code)
	}
	r.SetBasicAuth("root", "geheim1")
	rw = &recorder{h: http.Header{}}
	h.ServeHTTP(rw, r)
	if rw.code != 200 {
		t.Fatalf("basic auth: %d", rw.code)
	}
}

type recorder struct {
	h    http.Header
	code int
}

func (r *recorder) Header() http.Header         { return r.h }
func (r *recorder) Write(b []byte) (int, error) { return len(b), nil }
func (r *recorder) WriteHeader(c int)           { r.code = c }

func TestWebifListener(t *testing.T) {
	s, _ := newTestServer(t)
	s.Cfg.Mock = true
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	s.Cfg.WebifPort = port
	h := s.Handler()
	nw := map[string]string{"X-NextWebif": "1"}
	do(h, "POST", "/api/setup", `{"open":true}`, nw)
	if w := do(h, "PUT", "/api/webif", `{"enabled":true}`, nw); w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	var resp *http.Response
	var err error
	for i := 0; i < 30; i++ {
		resp, err = http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/web/powerstate")
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("port listener: %v", err)
	}
	resp.Body.Close()
	do(h, "PUT", "/api/webif", `{"enabled":false}`, nw)
	time.Sleep(200 * time.Millisecond)
	if _, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/web/powerstate"); err == nil {
		t.Fatal("listener still running after disabling")
	}
}
