package app

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (s *Server) streamRoutes() {
	s.mux.HandleFunc("GET /api/stream", s.handleStream)
	s.mux.HandleFunc("GET /api/file", s.handleFile)
	s.mux.HandleFunc("GET /api/m3u", s.handleM3U)
	s.mux.HandleFunc("GET /api/picon", s.handlePicon)
	s.hlsRoutes()
}

// recordingPath extracts the file of a recording reference
// "1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/x.ts".
func recordingPath(ref string) string {
	p := strings.SplitN(ref, ":", 11)
	if len(p) == 11 && strings.HasPrefix(p[10], "/") {
		return p[10]
	}
	return ""
}

func (s *Server) mediaAllowed(p string) bool {
	p = filepath.Clean(p)
	for _, root := range s.Cfg.MediaRoots {
		if p == root || strings.HasPrefix(p, strings.TrimRight(root, "/")+"/") {
			return true
		}
	}
	return false
}

func (s *Server) upstream(ref string, port int) string {
	if port == s.Cfg.Stream.Port {
		if host, rp, ok := s.streamRelay(ref); ok {
			return fmt.Sprintf("http://%s/%s", net.JoinHostPort(host, strconv.Itoa(rp)), relayKey(ref))
		}
	}
	u := s.E2.StreamURL(ref, port)
	if u != "" && s.Cfg.OpenWebifUser != "" {
		if pu, err := url.Parse(u); err == nil {
			pu.User = url.UserPassword(s.Cfg.OpenWebifUser, s.Cfg.OpenWebifPassword)
			u = pu.String()
		}
	}
	return u
}

type flushWriter struct {
	w io.Writer
	f http.Flusher
}

func (fw flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	if fw.f != nil {
		fw.f.Flush()
	}
	return n, err
}

func streamHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "no-store")
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ref := q.Get("ref")
	mode := q.Get("mode")
	if mode == "" || mode == "auto" {
		mode = s.Cfg.Stream.Mode
	}
	audio, _ := strconv.Atoi(q.Get("audio"))

	if s.Cfg.Mock {
		s.mockStream(w, r)
		return
	}
	if ref == "" {
		http.Error(w, "ref fehlt", 400)
		return
	}

	var up string
	if p := recordingPath(ref); p != "" {
		if _, err := os.Stat(p); err == nil && s.mediaAllowed(p) {
			up = "file:" + p
		} else {
			up = s.E2.FileURL(p)
		}
	} else if mode == "transcode" {
		up = s.upstream(ref, s.Cfg.Stream.TranscodePort)
	} else {
		up = s.upstream(ref, s.Cfg.Stream.Port)
	}

	switch mode {
	case "ffmpeg":
		in := up
		if strings.HasPrefix(in, "file:") {
			in = strings.TrimPrefix(in, "file:")
		}
		s.ffmpegStream(w, r, in, audio)
	case "external":
		tpl := s.Cfg.Stream.ExternalURL
		src := s.reachable(r, up)
		if strings.HasPrefix(up, "file:") {
			src = s.publicFileURL(r, strings.TrimPrefix(up, "file:"))
		}
		target := strings.NewReplacer("{url}", url.QueryEscape(src), "{ref}", url.QueryEscape(ref)).Replace(tpl)
		s.proxyStream(w, r, target)
	default:
		if strings.HasPrefix(up, "file:") {
			s.serveMedia(w, r, strings.TrimPrefix(up, "file:"))
			return
		}
		s.proxyStream(w, r, up)
	}
}

var streamClient = &http.Client{Transport: &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 8 * time.Second}).DialContext,
	ResponseHeaderTimeout: 20 * time.Second,
	DisableCompression:    true,
}}

func (s *Server) proxyStream(w http.ResponseWriter, r *http.Request, target string) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if rg := r.Header.Get("Range"); rg != "" {
		req.Header.Set("Range", rg)
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		http.Error(w, "Stream nicht erreichbar: "+err.Error(), 502)
		return
	}
	defer resp.Body.Close()
	streamHeaders(w)
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := resp.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	fl, _ := w.(http.Flusher)
	buf := make([]byte, 188*512)
	_, _ = io.CopyBuffer(flushWriter{w, fl}, resp.Body, buf)
}

func (s *Server) ffmpegStream(w http.ResponseWriter, r *http.Request, input string, audio int) {
	bin, err := exec.LookPath(s.Cfg.Stream.FFmpegPath)
	if err != nil {
		http.Error(w, "ffmpeg ist auf dem Receiver nicht installiert (opkg install ffmpeg)", 501)
		return
	}
	br := s.Cfg.Stream.AudioBitrate
	if br == "" {
		br = "192k"
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-fflags", "+genpts+discardcorrupt",
		"-analyzeduration", "1500000", "-probesize", "2500000", "-i", input,
		"-map", "0:v:0?", "-map", fmt.Sprintf("0:a:%d?", audio), "-sn",
		"-c:v", "copy", "-c:a", "aac", "-b:a", br, "-ac", "2",
		"-f", "mpegts", "-mpegts_flags", "+resend_headers", "pipe:1"}
	s.runFFmpeg(w, r, bin, args)
}

func (s *Server) runFFmpeg(w http.ResponseWriter, r *http.Request, bin string, args []string) {
	cmd := exec.CommandContext(r.Context(), bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cmd.Stderr = &logWriter{prefix: "ffmpeg: "}
	if err := cmd.Start(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	streamHeaders(w)
	w.WriteHeader(200)
	fl, _ := w.(http.Flusher)
	_, _ = io.CopyBuffer(flushWriter{w, fl}, stdout, make([]byte, 188*256))
	_ = cmd.Wait()
}

type logWriter struct{ prefix string }

func (l *logWriter) Write(p []byte) (int, error) {
	log.Print(l.prefix + strings.TrimSpace(string(p)))
	return len(p), nil
}

// mockStream produces a test picture with ffmpeg if available, so the player
// can be tested without a receiver.
func (s *Server) mockStream(w http.ResponseWriter, r *http.Request) {
	bin, err := exec.LookPath(s.Cfg.Stream.FFmpegPath)
	if err != nil {
		http.Error(w, "Demo-Modus: für ein Testbild wird ffmpeg benötigt", 501)
		return
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=25",
		"-f", "lavfi", "-i", "sine=frequency=330:sample_rate=48000",
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-g", "25", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k", "-f", "mpegts", "pipe:1"}
	s.runFFmpeg(w, r, bin, args)
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request, p string) {
	if !s.mediaAllowed(p) {
		http.Error(w, "Pfad nicht erlaubt", 403)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.Error(w, "keine Datei", 404)
		return
	}
	if strings.HasSuffix(strings.ToLower(p), ".ts") {
		w.Header().Set("Content-Type", "video/mp2t")
	}
	http.ServeContent(w, r, filepath.Base(p), st.ModTime(), f)
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(p)))
	}
	if _, err := os.Stat(p); err == nil {
		s.serveMedia(w, r, p)
		return
	}
	if u := s.E2.FileURL(p); u != "" {
		s.proxyStream(w, r, u)
		return
	}
	http.NotFound(w, r)
}

func requestHost(r *http.Request) string {
	h := r.Host
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func (s *Server) publicFileURL(r *http.Request, p string) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/api/file?path=%s", scheme, r.Host, url.QueryEscape(p))
}

// reachable rewrites a loopback upstream URL (NextWebif runs on the box and
// talks to 127.0.0.1) to an address other devices can reach.
func (s *Server) reachable(r *http.Request, up string) string {
	pu, err := url.Parse(up)
	if err != nil || pu.Host == "" {
		return up
	}
	host := s.Cfg.Stream.PublicHost
	if host == "" {
		if ip := net.ParseIP(pu.Hostname()); pu.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
			host = requestHost(r)
		} else {
			host = pu.Hostname()
		}
	}
	if p := pu.Port(); p != "" {
		pu.Host = net.JoinHostPort(host, p)
	} else {
		pu.Host = host
	}
	return pu.String()
}

// handleM3U returns a playlist for VLC/IINA/Infuse with the box's stream URL.
func (s *Server) handleM3U(w http.ResponseWriter, r *http.Request) {
	ref, name := r.URL.Query().Get("ref"), r.URL.Query().Get("name")
	var target string
	if p := recordingPath(ref); p != "" {
		target = s.publicFileURL(r, p)
	} else {
		up := s.upstream(ref, s.Cfg.Stream.Port)
		if up == "" {
			http.Error(w, "Im Demo-Modus nicht verfügbar", 501)
			return
		}
		target = s.reachable(r, up)
	}
	if name == "" {
		name = "Stream"
	}
	w.Header().Set("Content-Type", "audio/x-mpegurl")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", bouquetSafe(name)+".m3u"))
	fmt.Fprintf(w, "#EXTM3U\n#EXTINF:-1,%s\n%s\n", name, target)
}

func bouquetSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, s)
}

// ---- picons ----

var translit = strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "ß", "ss", "Ä", "a", "Ö", "o", "Ü", "u",
	"&", "and", "+", "plus", "*", "star", "ç", "c", "ş", "s", "ğ", "g", "ı", "i", "İ", "i", "é", "e", "è", "e")

func piconCandidates(ref, name string) []string {
	var out []string
	p := strings.Split(ref, ":")
	if len(p) >= 10 {
		f := append([]string(nil), p[:10]...)
		out = append(out, strings.ToUpper(strings.Join(f, "_")))
		if f[0] != "1" { // IPTV references
			f[0] = "1"
			out = append(out, strings.ToUpper(strings.Join(f, "_")))
		}
		if f[2] != "1" { // commonly packs only contain type 1
			f[2] = "1"
			out = append(out, strings.ToUpper(strings.Join(f, "_")))
		}
	}
	if name != "" {
		n := strings.ToLower(translit.Replace(name))
		var sb strings.Builder
		for _, r := range n {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				sb.WriteRune(r)
			}
		}
		if sb.Len() > 0 {
			out = append(out, sb.String())
		}
	}
	return out
}

type piconCache struct {
	mu sync.Mutex
	m  map[string]piconHit
}

type piconHit struct {
	path string
	at   time.Time
}

var picons = &piconCache{m: map[string]piconHit{}}

func (s *Server) handlePicon(w http.ResponseWriter, r *http.Request) {
	ref, name := r.URL.Query().Get("ref"), r.URL.Query().Get("name")
	key := ref + "|" + name
	picons.mu.Lock()
	hit, cached := picons.m[key]
	picons.mu.Unlock()
	if cached && time.Since(hit.at) < 10*time.Minute {
		if hit.path == "" {
			w.Header().Set("Cache-Control", "max-age=600")
			http.NotFound(w, r)
			return
		}
	}
	cands := piconCandidates(ref, name)
	if !cached || hit.path != "" {
		for _, dir := range s.Cfg.PiconDirs {
			for _, c := range cands {
				p := filepath.Join(dir, c+".png")
				if _, err := os.Stat(p); err == nil {
					picons.mu.Lock()
					picons.m[key] = piconHit{path: p, at: time.Now()}
					picons.mu.Unlock()
					w.Header().Set("Cache-Control", "max-age=86400")
					http.ServeFile(w, r, p)
					return
				}
			}
		}
	}
	// remote mode: ask OpenWebif
	if !s.Cfg.Mock {
		for _, c := range cands {
			c2, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			body, ct, err := s.E2.Picon(c2, c+".png")
			if err == nil {
				w.Header().Set("Content-Type", ct)
				w.Header().Set("Cache-Control", "max-age=86400")
				io.Copy(w, body)
				body.Close()
				cancel()
				return
			}
			cancel()
		}
	}
	picons.mu.Lock()
	picons.m[key] = piconHit{at: time.Now()}
	picons.mu.Unlock()
	w.Header().Set("Cache-Control", "max-age=600")
	http.NotFound(w, r)
}
