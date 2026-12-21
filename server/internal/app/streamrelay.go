package app

// Stream relay (OpenATV): services listed in /etc/enigma2/whitelist_streamrelay
// are descrambled by the softcam's stream relay (oscam-emu, icam) on port
// 17999. enigma2 itself plays them from there, so streaming them from port
// 8001 only gives a scrambled picture. NextWebif sends those services to the
// relay instead – for the browser player as well as in m3u playlists for apps.

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type relayInfo struct {
	mu       sync.Mutex
	checked  time.Time
	listMod  time.Time
	setMod   time.Time
	services map[string]bool
	host     string
	port     int
}

// relayKey is enigma2's compare string: the first ten fields, upper case.
func relayKey(ref string) string {
	p := strings.Split(strings.TrimSpace(ref), ":")
	if len(p) < 10 {
		return ""
	}
	return strings.ToUpper(strings.Join(p[:10], ":")) + ":"
}

func (s *Server) relayRefresh() *relayInfo {
	r := &s.relay
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.checked) < 5*time.Second {
		return r
	}
	r.checked = time.Now()
	dir := s.Cfg.SettingsDir
	if dir == "" {
		dir = "/etc/enigma2"
	}
	list := filepath.Join(dir, "whitelist_streamrelay")
	if st, err := os.Stat(list); err != nil {
		r.services = nil
	} else if !st.ModTime().Equal(r.listMod) {
		r.listMod = st.ModTime()
		r.services = map[string]bool{}
		if f, err := os.Open(list); err == nil {
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				if k := relayKey(sc.Text()); k != "" {
					r.services[k] = true
				}
			}
			f.Close()
		}
	}
	// relay address: enigma2 only writes non-default values to its settings
	set := filepath.Join(dir, "settings")
	if st, err := os.Stat(set); err == nil && !st.ModTime().Equal(r.setMod) {
		r.setMod = st.ModTime()
		r.host, r.port = "127.0.0.1", 17999
		if f, err := os.Open(set); err == nil {
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 64<<10), 1<<20)
			for sc.Scan() {
				k, v, ok := strings.Cut(sc.Text(), "=")
				if !ok {
					continue
				}
				switch k {
				case "config.misc.softcam_streamrelay_port":
					if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
						r.port = n
					}
				case "config.misc.softcam_streamrelay_url":
					// ConfigIP is stored as "[127, 0, 0, 1]" or "127.0.0.1"
					v = strings.NewReplacer("[", "", "]", "", " ", "", ",", ".").Replace(v)
					if v != "" {
						r.host = v
					}
				}
			}
			f.Close()
		}
	}
	if r.port == 0 {
		r.host, r.port = "127.0.0.1", 17999
	}
	return r
}

// streamRelay returns the relay's host and port if the service is meant to
// be played through it.
func (s *Server) streamRelay(ref string) (host string, port int, ok bool) {
	if s.Cfg.Mock {
		return "", 0, false
	}
	r := s.relayRefresh()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.services[relayKey(ref)] {
		return r.host, r.port, true
	}
	return "", 0, false
}

func isLoopback(h string) bool {
	return h == "127.0.0.1" || h == "localhost" || h == "::1" || h == ""
}
