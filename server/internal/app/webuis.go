package app

// Web interfaces of other software on the receiver (OSCam, NCam, CCcam,
// OpenWebif, Tvheadend, …), detected from the listening TCP sockets and the
// processes that own them, so NextWebif can link them like OpenWebif does.

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type webUI struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Port    int    `json:"port"`
	Scheme  string `json:"scheme"`
	Path    string `json:"path,omitempty"`
	Process string `json:"process"`
}

// known programs: process name prefix → display name, path
var webUIKnown = []struct {
	prefix, name, path string
	ports              []int // empty: every listening port is a web UI
}{
	{"oscam", "OSCam", "", nil},
	{"ncam", "NCam", "", nil},
	{"cccam", "CCcam", "", []int{16001}},
	{"gbox", "GBox", "", nil},
	{"tvheadend", "Tvheadend", "", []int{9981}},
	{"minidlna", "MiniDLNA", "", []int{8200}},
	{"transmission", "Transmission", "/transmission/web/", []int{9091}},
	{"xupnpd", "xupnpd", "", []int{4044}},
	{"pyload", "pyLoad", "", nil},
	{"lighttpd", "Webserver", "", nil},
	{"uhttpd", "Webserver", "", nil},
	{"nginx", "Webserver", "", nil},
}

var webUICache struct {
	sync.Mutex
	at   time.Time
	list []webUI
}

func (s *Server) handleWebUIs(w http.ResponseWriter, r *http.Request) {
	webUICache.Lock()
	defer webUICache.Unlock()
	if time.Since(webUICache.at) > 30*time.Second {
		webUICache.list = s.detectWebUIs()
		webUICache.at = time.Now()
	}
	writeJSON(w, 200, webUICache.list)
}

func (s *Server) detectWebUIs() []webUI {
	if s.Cfg.Mock {
		return []webUI{
			{ID: "oscam", Name: "OSCam", Port: 8888, Scheme: "http", Process: "oscam"},
			{ID: "openwebif", Name: "OpenWebif", Port: 80, Scheme: "http", Process: "enigma2"},
		}
	}
	ports := listeningPorts()
	out := []webUI{}
	seen := map[int]bool{}
	own := map[int]bool{s.webifPort(): s.Cfg.Port80}
	if _, p, err := splitListen(s.Cfg.Listen); err == nil {
		own[p] = true
	}
	streamPorts := map[int]bool{s.Cfg.Stream.Port: true, s.Cfg.Stream.TranscodePort: true, 8001: true, 8002: true, 8003: true}
	owPorts := s.openWebifPorts()
	relay := s.relayRefresh()
	relay.mu.Lock()
	streamPorts[relay.port] = true // the softcam's stream relay is no web UI
	relay.mu.Unlock()

	for _, lp := range ports {
		if seen[lp.port] || own[lp.port] {
			continue
		}
		proc := strings.ToLower(lp.proc)
		switch {
		case proc == "enigma2":
			if streamPorts[lp.port] {
				continue
			}
			if scheme, ok := owPorts[lp.port]; ok {
				out = append(out, webUI{ID: "openwebif-" + strconv.Itoa(lp.port), Name: "OpenWebif", Port: lp.port, Scheme: scheme, Process: lp.proc})
				seen[lp.port] = true
			}
			continue
		case proc == "nextwebif":
			continue
		case streamPorts[lp.port]:
			continue
		}
		for _, k := range webUIKnown {
			if !strings.HasPrefix(proc, k.prefix) {
				continue
			}
			if len(k.ports) > 0 && !containsInt(k.ports, lp.port) {
				break
			}
			ui := webUI{ID: k.prefix + "-" + strconv.Itoa(lp.port), Name: k.name, Port: lp.port, Scheme: "http", Path: k.path, Process: lp.proc}
			if k.prefix == "oscam" || k.prefix == "ncam" {
				cfg := camWebif(k.prefix)
				if cfg.port != 0 && cfg.port != lp.port {
					break // a client/reader port of the softcam, not its web UI
				}
				if cfg.https {
					ui.Scheme = "https"
				}
			}
			out = append(out, ui)
			seen[lp.port] = true
			break
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Name != out[b].Name {
			return out[a].Name < out[b].Name
		}
		return out[a].Port < out[b].Port
	})
	return out
}

func containsInt(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func splitListen(addr string) (string, int, error) {
	i := strings.LastIndex(addr, ":")
	p, err := strconv.Atoi(addr[i+1:])
	return addr[:max(i, 0)], p, err
}

// openWebifPorts reads OpenWebif's HTTP/HTTPS ports from enigma2's settings
// (only non-default values are stored there).
func (s *Server) openWebifPorts() map[int]string {
	out := map[int]string{80: "http"}
	if s.Cfg.OpenWebifMovedPort != 0 {
		out = map[int]string{s.Cfg.OpenWebifMovedPort: "http"}
	}
	https := false
	httpsPort := 443
	dir := s.Cfg.SettingsDir
	if dir == "" {
		dir = "/etc/enigma2"
	}
	f, err := os.Open(filepath.Join(dir, "settings"))
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		k, v, _ := strings.Cut(sc.Text(), "=")
		switch k {
		case "config.OpenWebif.port":
			if n, err := strconv.Atoi(v); err == nil {
				out = map[int]string{n: "http"}
			}
		case "config.OpenWebif.https_enabled":
			https = v == "True" || v == "true"
		case "config.OpenWebif.https_port":
			if n, err := strconv.Atoi(v); err == nil {
				httpsPort = n
			}
		}
	}
	if https {
		out[httpsPort] = "https"
	}
	return out
}

type camConf struct {
	port  int
	https bool
}

// camWebif reads httpport from the [webif] section of oscam.conf/ncam.conf.
// A leading "+" means HTTPS.
func camWebif(name string) camConf {
	return camWebifIn([]string{"/etc/tuxbox/config", "/etc/tuxbox/config/" + name, "/var/tuxbox/config", "/usr/keys", "/etc/" + name, "/var/keys"}, name)
}

func (c camConf) String() string { return strconv.Itoa(c.port) }

func camWebifIn(dirs []string, name string) camConf {
	for _, d := range dirs {
		f, err := os.Open(filepath.Join(d, name+".conf"))
		if err != nil {
			continue
		}
		var c camConf
		section := ""
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "[") {
				section = strings.ToLower(strings.Trim(line, "[] "))
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok || section != "webif" || strings.TrimSpace(strings.ToLower(k)) != "httpport" {
				continue
			}
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, "+") {
				c.https = true
				v = v[1:]
			}
			c.port, _ = strconv.Atoi(v)
		}
		f.Close()
		return c
	}
	return camConf{}
}

type listenPort struct {
	port int
	proc string
}

// listeningPorts maps listening TCP sockets to the processes owning them.
func listeningPorts() []listenPort {
	inodes := map[string]int{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Scan() // header
		for sc.Scan() {
			fs := strings.Fields(sc.Text())
			if len(fs) < 10 || fs[3] != "0A" { // 0A = LISTEN
				continue
			}
			_, hexPort, _ := strings.Cut(fs[1], ":")
			p, err := strconv.ParseInt(hexPort, 16, 32)
			if err != nil {
				continue
			}
			// skip sockets bound to loopback only (127.0.0.1 / ::1)
			addr, _, _ := strings.Cut(fs[1], ":")
			if addr == "0100007F" || addr == "00000000000000000000000001000000" {
				continue
			}
			inodes[fs[9]] = int(p)
		}
		fh.Close()
	}
	out := []listenPort{}
	if len(inodes) == 0 {
		return out
	}
	procs, _ := os.ReadDir("/proc")
	for _, pd := range procs {
		pid := pd.Name()
		if pid[0] < '0' || pid[0] > '9' {
			continue
		}
		fds, err := os.ReadDir("/proc/" + pid + "/fd")
		if err != nil {
			continue
		}
		var comm string
		for _, fd := range fds {
			link, err := os.Readlink("/proc/" + pid + "/fd/" + fd.Name())
			if err != nil || !strings.HasPrefix(link, "socket:[") {
				continue
			}
			ino := strings.TrimSuffix(strings.TrimPrefix(link, "socket:["), "]")
			port, ok := inodes[ino]
			if !ok {
				continue
			}
			if comm == "" {
				b, _ := os.ReadFile("/proc/" + pid + "/comm")
				comm = strings.TrimSpace(string(b))
			}
			out = append(out, listenPort{port: port, proc: comm})
			delete(inodes, ino)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].port < out[b].port })
	return out
}
