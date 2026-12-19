package app

// NextWebif as the receiver's main web interface on port 80.
//
// When enabled, NextWebif additionally listens on port 80 (its own port, 8090
// by default, keeps working as a fallback). If OpenWebif is installed it is
// moved to another port first (config.OpenWebif.port, then a GUI restart),
// so it stays reachable and NextWebif can still fall back to it. Until the
// port is free the listener keeps retrying.

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultOWIFPort = 8088

type webifState struct {
	mu        sync.Mutex
	ln        net.Listener
	stop      chan struct{}
	listening bool
	lastErr   string
}

// OpenWebifBase can be set by main to let the takeover repoint the OpenWebif
// fallback adapter.
type baseSetter interface{ SetBase(string) error }

func (s *Server) webifPort() int {
	if s.Cfg.WebifPort > 0 {
		return s.Cfg.WebifPort
	}
	return 80
}

// StartWebif starts the port-80 listener if it is enabled in the config.
func (s *Server) StartWebif() {
	if s.openWebifLoops() {
		port := s.Cfg.OpenWebifMovedPort
		if port == 0 {
			port = defaultOWIFPort
		}
		s.repointOpenWebif(port)
	}
	if s.Cfg.Port80 {
		s.startListener()
	}
}

func (s *Server) startListener() {
	st := &s.webif
	st.mu.Lock()
	if st.stop != nil {
		st.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	st.stop = stop
	st.mu.Unlock()
	addr := ":" + strconv.Itoa(s.webifPort())
	go func() {
		logged := false
		for {
			ln, err := net.Listen("tcp", addr)
			if err == nil {
				st.mu.Lock()
				if st.stop != stop { // disabled meanwhile
					st.mu.Unlock()
					ln.Close()
					return
				}
				st.ln, st.listening, st.lastErr = ln, true, ""
				st.mu.Unlock()
				log.Printf("NextWebif läuft jetzt auch auf Port %d", s.webifPort())
				hs := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
				err = hs.Serve(ln)
				st.mu.Lock()
				st.listening, st.ln = false, nil
				st.mu.Unlock()
				select {
				case <-stop:
					return
				default:
				}
			}
			st.mu.Lock()
			if err != nil {
				st.lastErr = err.Error()
			}
			st.mu.Unlock()
			if !logged && err != nil {
				log.Printf("Port %d noch belegt, versuche es weiter: %v", s.webifPort(), err)
				logged = true
			}
			select {
			case <-stop:
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
}

func (s *Server) stopListener() {
	st := &s.webif
	st.mu.Lock()
	if st.stop != nil {
		close(st.stop)
		st.stop = nil
	}
	if st.ln != nil {
		st.ln.Close()
		st.ln = nil
	}
	st.listening = false
	st.mu.Unlock()
}

// openWebifPort reads OpenWebif's configured port; ok=false if it is not
// installed.
func (s *Server) openWebifPort(ctx context.Context) (int, bool) {
	sets, err := s.E2.Settings(ctx)
	if err != nil {
		return 0, false
	}
	for _, v := range sets {
		if v.Key == "config.OpenWebif.port" {
			n, _ := strconv.Atoi(strings.TrimSpace(v.Value))
			return n, true
		}
	}
	return 0, false
}

func (s *Server) handleWebifGet(w http.ResponseWriter, r *http.Request) {
	c, cancel := ctx(r)
	defer cancel()
	st := &s.webif
	st.mu.Lock()
	listening, lastErr := st.listening, st.lastErr
	st.mu.Unlock()
	owPort, owInstalled := 0, false
	if !s.Cfg.Mock {
		owPort, owInstalled = s.openWebifPort(c)
	}
	writeJSON(w, 200, map[string]any{
		"enabled": s.Cfg.Port80, "port": s.webifPort(), "listening": listening, "error": lastErr,
		"openwebifInstalled": owInstalled, "openwebifPort": owPort, "unknown": compatLog.list(),
	})
}

func (s *Server) handleWebifPut(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Enabled bool `json:"enabled"`
	}
	if err := decode(r, &v); err != nil {
		fail(w, err)
		return
	}
	c, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	msg, err := s.setWebif(c, v.Enabled)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "message": msg})
}

func (s *Server) setWebif(ctx context.Context, on bool) (string, error) {
	if on == s.Cfg.Port80 {
		if on {
			s.startListener()
		}
		return "unverändert", nil
	}
	port := s.webifPort()
	msg := ""
	owPort, owInstalled := 0, false
	if !s.Cfg.Mock {
		owPort, owInstalled = s.openWebifPort(ctx)
	}
	restartGUI := false
	if on {
		if owInstalled && owPort == port {
			target := s.Cfg.OpenWebifMovedPort
			if target == 0 {
				target = defaultOWIFPort
			}
			if err := s.E2.SetSetting(ctx, "config.OpenWebif.port", strconv.Itoa(target)); err != nil {
				return "", fmt.Errorf("OpenWebif konnte nicht verlegt werden: %w", err)
			}
			s.Cfg.OpenWebifMovedPort = target
			s.repointOpenWebif(target)
			restartGUI = true
			msg = fmt.Sprintf("OpenWebif läuft künftig auf Port %d. Die Oberfläche der Box startet neu, danach übernimmt NextWebif Port %d.", target, port)
		} else {
			msg = fmt.Sprintf("NextWebif übernimmt Port %d.", port)
		}
		s.Cfg.Port80 = true
		if err := s.Cfg.Save(); err != nil {
			return "", err
		}
		s.startListener()
	} else {
		s.stopListener()
		s.Cfg.Port80 = false
		msg = fmt.Sprintf("NextWebif gibt Port %d frei.", port)
		if owInstalled && s.Cfg.OpenWebifMovedPort != 0 && owPort == s.Cfg.OpenWebifMovedPort {
			if err := s.E2.SetSetting(ctx, "config.OpenWebif.port", strconv.Itoa(port)); err != nil {
				return "", fmt.Errorf("OpenWebif konnte nicht zurückverlegt werden: %w", err)
			}
			s.repointOpenWebif(port)
			s.Cfg.OpenWebifMovedPort = 0
			restartGUI = true
			msg += " OpenWebif kommt nach dem Neustart der Oberfläche zurück auf diesen Port."
		}
		if err := s.Cfg.Save(); err != nil {
			return "", err
		}
	}
	if restartGUI {
		go func() {
			time.Sleep(800 * time.Millisecond)
			c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := s.E2.Power(c, 3); err != nil {
				log.Printf("GUI-Neustart fehlgeschlagen: %v", err)
			}
		}()
	}
	return msg, nil
}

// repointOpenWebif keeps the OpenWebif fallback away from our own port – it
// would otherwise call NextWebif itself.
func (s *Server) repointOpenWebif(port int) {
	u := "http://127.0.0.1"
	if port != 80 {
		u += ":" + strconv.Itoa(port)
	}
	s.Cfg.OpenWebifURL = u
	if s.OW != nil {
		if err := s.OW.SetBase(u); err != nil {
			log.Printf("OpenWebif-Adresse: %v", err)
		}
	}
}

// openWebifLoops reports whether the OpenWebif fallback would talk to
// NextWebif's own port-80 listener.
func (s *Server) openWebifLoops() bool {
	if !s.Cfg.Port80 {
		return false
	}
	u := strings.TrimPrefix(strings.TrimPrefix(s.Cfg.OpenWebifURL, "http://"), "https://")
	host, port, err := net.SplitHostPort(strings.TrimRight(u, "/"))
	if err != nil {
		host, port = strings.TrimRight(u, "/"), "80"
	}
	local := host == "127.0.0.1" || host == "localhost" || host == "::1"
	return local && port == strconv.Itoa(s.webifPort())
}
