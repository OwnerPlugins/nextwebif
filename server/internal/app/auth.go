package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const cookieName = "nextwebif_session"

func hashPassword(secret, pw string) string {
	h := sha256.Sum256([]byte(secret + ":" + pw))
	return "sha256:" + hex.EncodeToString(h[:])
}

func (s *Server) checkPassword(pw string) bool {
	stored := s.Cfg.Password
	if !strings.HasPrefix(stored, "sha256:") { // plain text in config file
		return subtle.ConstantTimeCompare([]byte(stored), []byte(pw)) == 1
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(hashPassword(s.Cfg.SessionSecret, pw))) == 1
}

func (s *Server) sign(exp int64) string {
	m := hmac.New(sha256.New, []byte(s.Cfg.SessionSecret))
	m.Write([]byte(strconv.FormatInt(exp, 10)))
	return strconv.FormatInt(exp, 10) + "." + hex.EncodeToString(m.Sum(nil))
}

func (s *Server) validSession(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	expS, _, found := strings.Cut(c.Value, ".")
	if !found {
		return false
	}
	exp, err := strconv.ParseInt(expS, 10, 64)
	if err != nil || exp < time.Now().Unix() {
		return false
	}
	return hmac.Equal([]byte(c.Value), []byte(s.sign(exp)))
}

// setupRequired: a fresh installation has neither a password nor the
// explicit decision to run without one.
func (s *Server) setupRequired() bool {
	return !s.Cfg.Mock && !s.Cfg.SetupDone && s.Cfg.Password == ""
}

// csrfOK: state-changing requests must carry our custom header. Browsers do
// not let other web sites set it without a CORS preflight, which we never
// allow, so a malicious page in the LAN cannot drive the receiver.
func csrfOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if r.Header.Get("X-NextWebif") == "" {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || u.Host != r.Host {
			return false
		}
	}
	return true
}

func (s *Server) auth(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			h.ServeHTTP(w, r)
			return
		}
		if !csrfOK(r) {
			writeJSON(w, http.StatusForbidden, apiError{Error: "Anfrage abgelehnt (fehlender NextWebif-Header)"})
			return
		}
		switch r.URL.Path {
		case "/api/login", "/api/session", "/api/app", "/api/setup":
			h.ServeHTTP(w, r)
			return
		}
		if s.setupRequired() {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Einrichtung erforderlich", "setup": true})
			return
		}
		if s.Cfg.Password == "" {
			h.ServeHTTP(w, r)
			return
		}
		if !s.validSession(r) {
			writeJSON(w, http.StatusUnauthorized, apiError{Error: "Anmeldung erforderlich"})
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]bool{
		"authRequired":  s.Cfg.Password != "",
		"authenticated": s.Cfg.Password == "" || s.validSession(r),
		"setupRequired": s.setupRequired(),
	})
}

func (s *Server) setCookie(w http.ResponseWriter) {
	exp := time.Now().Add(30 * 24 * time.Hour).Unix()
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.sign(exp), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Expires: time.Unix(exp, 0)})
}

// handleSetup completes the first-run dialog: set a password, or run open
// (only sensible in a trusted home network).
func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.setupRequired() {
		writeJSON(w, http.StatusConflict, apiError{Error: "NextWebif ist bereits eingerichtet"})
		return
	}
	var req struct {
		Password string `json:"password"`
		Open     bool   `json:"open"`
	}
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	if !req.Open && len([]rune(req.Password)) < 6 {
		writeJSON(w, http.StatusBadRequest, apiError{Error: "Das Passwort muss mindestens 6 Zeichen haben"})
		return
	}
	s.Cfg.mu.Lock()
	if !req.Open {
		s.Cfg.Password = hashPassword(s.Cfg.SessionSecret, req.Password)
	}
	s.Cfg.SetupDone = true
	s.Cfg.mu.Unlock()
	if err := s.Cfg.Save(); err != nil {
		fail(w, err)
		return
	}
	if !req.Open {
		s.setCookie(w)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password string }
	if err := decode(r, &req); err != nil {
		fail(w, err)
		return
	}
	if s.Cfg.Password != "" && !s.checkPassword(req.Password) {
		time.Sleep(700 * time.Millisecond)
		writeJSON(w, http.StatusUnauthorized, apiError{Error: "Falsches Passwort"})
		return
	}
	s.setCookie(w)
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}
