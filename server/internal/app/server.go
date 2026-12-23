package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/bouquet"
	"github.com/denuemaster/nextwebif/server/internal/enigma"
)

var Version = "dev"

type Server struct {
	Cfg     *Config
	E2      enigma.Adapter
	Store   *bouquet.Store
	hub     *Hub
	mux     *http.ServeMux
	backupM sync.Mutex
	OW      baseSetter // OpenWebif fallback adapter, if any
	webif   webifState
	relay   relayInfo
	lastBak time.Time
}

func New(cfg *Config, e2 enigma.Adapter, store *bouquet.Store) *Server {
	s := &Server{Cfg: cfg, E2: e2, Store: store, mux: http.NewServeMux()}
	s.hub = NewHub(e2)
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return logRequests(s.compat(s.auth(s.mux)))
}

// ---- helpers ----

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	if v == nil {
		v = map[string]bool{"ok": true}
	}
	writeJSON(w, 200, v)
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusBadGateway
	if errors.Is(err, bouquet.ErrInvalidFile) || errors.Is(err, errBadRequest) {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, apiError{Error: err.Error()})
}

var errBadRequest = errors.New("ungültige Anfrage")

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v); err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return nil
}

func qint(r *http.Request, k string) int64 {
	v, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64)
	return v
}

func ctx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 25*time.Second)
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(c int) { r.code = c; r.ResponseWriter.WriteHeader(c) }
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		h.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/events" && r.URL.Path != "/api/picon" {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.code, time.Since(start).Round(time.Millisecond))
		}
	})
}

// ---- routes ----

func (s *Server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/app", s.handleApp)
	m.HandleFunc("GET /api/session", s.handleSession)
	m.HandleFunc("POST /api/login", s.handleLogin)
	m.HandleFunc("POST /api/logout", s.handleLogout)
	m.HandleFunc("POST /api/setup", s.handleSetup)
	m.HandleFunc("GET /api/events", s.hub.ServeSSE)

	m.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Status(c)
		ok(w, v, err)
	})
	m.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Info(c)
		ok(w, v, err)
	})
	m.HandleFunc("GET /api/tuners", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Tuners(c)
		if v == nil {
			v = []enigma.Tuner{}
		}
		ok(w, v, err)
	})
	m.HandleFunc("GET /api/signal", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Signal(c)
		ok(w, v, err)
	})
	m.HandleFunc("GET /api/bouquets", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Bouquets(c, r.URL.Query().Get("radio") == "1")
		if v == nil {
			v = []enigma.Bouquet{}
		}
		ok(w, v, err)
	})
	m.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Services(c, r.URL.Query().Get("ref"))
		if v == nil {
			v = []enigma.Service{}
		}
		ok(w, v, err)
	})
	m.HandleFunc("POST /api/zap", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Ref string }
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		err := s.E2.Zap(c, req.Ref)
		s.hub.Poke()
		ok(w, nil, err)
	})
	m.HandleFunc("POST /api/key", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Code int
			Long bool
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		err := s.E2.Key(c, req.Code, req.Long)
		s.hub.Poke()
		ok(w, nil, err)
	})
	m.HandleFunc("POST /api/volume", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Action string }
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		err := s.E2.Volume(c, req.Action)
		s.hub.Poke()
		ok(w, nil, err)
	})
	m.HandleFunc("POST /api/power", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ State int }
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		err := s.E2.Power(c, req.State)
		s.hub.Poke()
		ok(w, nil, err)
	})
	m.HandleFunc("POST /api/message", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Text    string
			Type    int
			Timeout int
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.Message(c, req.Text, req.Type, req.Timeout))
	})

	epg := func(f func(c context.Context, r *http.Request) ([]enigma.Event, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c, cancel := ctx(r)
			defer cancel()
			v, err := f(c, r)
			if v == nil {
				v = []enigma.Event{}
			}
			ok(w, v, err)
		}
	}
	m.HandleFunc("GET /api/epg/now", epg(func(c context.Context, r *http.Request) ([]enigma.Event, error) {
		return s.E2.EPGNow(c, r.URL.Query().Get("bref"))
	}))
	m.HandleFunc("GET /api/epg/next", epg(func(c context.Context, r *http.Request) ([]enigma.Event, error) {
		return s.E2.EPGNext(c, r.URL.Query().Get("bref"))
	}))
	m.HandleFunc("GET /api/epg/service", epg(func(c context.Context, r *http.Request) ([]enigma.Event, error) {
		return s.E2.EPGService(c, r.URL.Query().Get("ref"))
	}))
	m.HandleFunc("GET /api/epg/multi", epg(func(c context.Context, r *http.Request) ([]enigma.Event, error) {
		from, to := qint(r, "from"), qint(r, "to")
		if from == 0 {
			from = time.Now().Unix()
		}
		if to <= from {
			to = from + 6*3600
		}
		return s.E2.EPGMulti(c, r.URL.Query().Get("bref"), from, to)
	}))
	m.HandleFunc("GET /api/epg/search", epg(func(c context.Context, r *http.Request) ([]enigma.Event, error) {
		return s.E2.EPGSearch(c, r.URL.Query().Get("q"))
	}))

	m.HandleFunc("GET /api/timers", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Timers(c)
		if v == nil {
			v = []enigma.Timer{}
		}
		ok(w, v, err)
	})
	m.HandleFunc("POST /api/timers", func(w http.ResponseWriter, r *http.Request) {
		var req enigma.TimerRequest
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.TimerAdd(c, req))
	})
	m.HandleFunc("DELETE /api/timers", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.TimerDelete(c, r.URL.Query().Get("ref"), qint(r, "begin"), qint(r, "end")))
	})
	m.HandleFunc("POST /api/timers/toggle", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Ref        string
			Begin, End int64
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.TimerToggle(c, req.Ref, req.Begin, req.End))
	})

	m.HandleFunc("GET /api/movies", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Movies(c, r.URL.Query().Get("dir"))
		if v.Movies == nil {
			v.Movies = []enigma.Movie{}
		}
		ok(w, v, err)
	})
	m.HandleFunc("DELETE /api/movies", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.MovieDelete(c, r.URL.Query().Get("ref")))
	})

	m.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		v, err := s.E2.Settings(c)
		ok(w, v, err)
	})
	m.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var req enigma.Setting
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.SetSetting(c, req.Key, req.Value))
	})
	m.HandleFunc("GET /api/screenshot", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		width := int(qint(r, "w"))
		if width == 0 {
			width = 1280
		}
		body, ct, err := s.E2.Screenshot(c, r.URL.Query().Get("mode"), width)
		if err != nil {
			fail(w, err)
			return
		}
		defer body.Close()
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		io.Copy(w, body)
	})

	m.HandleFunc("GET /api/config", s.handleConfigGet)
	m.HandleFunc("PUT /api/config", s.handleConfigPut)

	s.streamRoutes()
	s.bouquetRoutes()
	s.packageRoutes()
	m.HandleFunc("PUT /api/language", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Language string `json:"language"`
		}
		if err := decode(r, &v); err != nil {
			fail(w, err)
			return
		}
		if !regexp.MustCompile(`^(auto|[a-z]{2})$`).MatchString(v.Language) {
			fail(w, fmt.Errorf("%w: language", errBadRequest))
			return
		}
		s.Cfg.Language = v.Language
		ok(w, nil, s.Cfg.Save())
	})
	m.HandleFunc("GET /api/webif", s.handleWebifGet)
	m.HandleFunc("GET /api/webuis", s.handleWebUIs)
	m.HandleFunc("PUT /api/webif", s.handleWebifPut)
	m.HandleFunc("GET /api/compat/log", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, compatLog.list())
	})
	m.Handle("/", staticHandler())
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	_, ffErr := exec.LookPath(s.Cfg.Stream.FFmpegPath)
	c, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	info, _ := s.E2.Info(c)
	cancel()
	writeJSON(w, 200, map[string]any{
		"transcoding":   info.Transcoding,
		"name":          "NextWebif",
		"version":       Version,
		"adapter":       s.E2.Name(),
		"mock":          s.Cfg.Mock,
		"language":      firstStr(s.Cfg.Language, "auto"),
		"bouquetEditor": s.Store != nil && s.Store.Available(),
		"streamMode":    s.Cfg.Stream.Mode,
		"ffmpeg":        ffErr == nil,
		"authRequired":  s.Cfg.Password != "",
		"setupRequired": s.setupRequired(),
	})
}

type configView struct {
	Backend           string       `json:"backend"`
	OpenWebifURL      string       `json:"openwebifUrl"`
	OpenWebifUser     string       `json:"openwebifUser"`
	OpenWebifPassword string       `json:"openwebifPassword"`
	SettingsDir       string       `json:"settingsDir"`
	BackupDir         string       `json:"backupDir"`
	PiconDirs         []string     `json:"piconDirs"`
	AutoReload        bool         `json:"autoReload"`
	Password          string       `json:"password"`
	PasswordSet       bool         `json:"passwordSet"`
	Stream            StreamConfig `json:"stream"`
}

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	c := s.Cfg
	writeJSON(w, 200, configView{
		Backend: c.Backend, OpenWebifURL: c.OpenWebifURL, OpenWebifUser: c.OpenWebifUser, SettingsDir: c.SettingsDir, BackupDir: c.BackupDir,
		PiconDirs: c.PiconDirs, AutoReload: c.AutoReload, PasswordSet: c.Password != "", Stream: c.Stream,
	})
}

// handleConfigPut updates the settings that take effect without a restart.
// Connection settings are saved and used after a restart.
func (s *Server) handleConfigPut(w http.ResponseWriter, r *http.Request) {
	var v configView
	if err := decode(r, &v); err != nil {
		fail(w, err)
		return
	}
	c := s.Cfg
	c.mu.Lock()
	c.OpenWebifURL, c.OpenWebifUser = v.OpenWebifURL, v.OpenWebifUser
	switch v.Backend {
	case "auto", "bridge", "openwebif":
		c.Backend = v.Backend
	}
	if v.OpenWebifPassword != "" {
		c.OpenWebifPassword = v.OpenWebifPassword
	}
	c.SettingsDir, c.BackupDir, c.PiconDirs, c.AutoReload = v.SettingsDir, v.BackupDir, v.PiconDirs, v.AutoReload
	switch v.Password {
	case "":
	case "-":
		c.Password = ""
		c.SetupDone = true
	default:
		if len([]rune(v.Password)) < 6 {
			c.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, apiError{Error: "Das Passwort muss mindestens 6 Zeichen haben"})
			return
		}
		c.Password = hashPassword(c.SessionSecret, v.Password)
		c.SetupDone = true
	}
	if v.Stream.Port == 0 {
		v.Stream.Port = 8001
	}
	c.Stream = v.Stream
	c.mu.Unlock()
	if s.openWebifLoops() {
		// OpenWebif cannot live on the port NextWebif took over
		port := c.OpenWebifMovedPort
		if port == 0 {
			port = defaultOWIFPort
		}
		s.repointOpenWebif(port)
	}
	ok(w, nil, c.Save())
}
