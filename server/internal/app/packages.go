package app

// Install .ipk packages uploaded through the web interface.
//
// The upload is stored in /tmp/nextwebif-pkg and installed with opkg in the
// background. opkg runs in its own process group and writes its output and
// exit code to files, so the job survives a restart of NextWebif itself –
// which is exactly what happens when a NextWebif update is installed this
// way.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const pkgMaxSize = 200 << 20

var (
	pkgDir    = filepath.Join(os.TempDir(), "nextwebif-pkg")
	pkgNameRE = regexp.MustCompile(`[^A-Za-z0-9._+-]+`)
	jobIDRE   = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

type pkgJob struct {
	ID       string    `json:"id"`
	File     string    `json:"file"`
	Started  time.Time `json:"started"`
	State    string    `json:"state"` // running | ok | failed | unknown
	ExitCode *int      `json:"exitCode,omitempty"`
	Output   string    `json:"output,omitempty"`
}

func (s *Server) packageRoutes() {
	m := s.mux
	m.HandleFunc("POST /api/packages/install", s.handlePkgInstall)
	m.HandleFunc("GET /api/packages/jobs", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, listPkgJobs())
	})
	m.HandleFunc("GET /api/packages/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !jobIDRE.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		j, err := readPkgJob(id, true)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, 200, j)
	})
}

func (s *Server) handlePkgInstall(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Query().Get("name"))
	name = pkgNameRE.ReplaceAllString(name, "_")
	if !strings.HasSuffix(strings.ToLower(name), ".ipk") || len(name) < 5 {
		fail(w, fmt.Errorf("%w: nur .ipk-Pakete", errBadRequest))
		return
	}
	opkg := "opkg"
	if s.Cfg.Mock {
		opkg = ""
	} else if _, err := exec.LookPath(opkg); err != nil {
		fail(w, fmt.Errorf("%w: opkg ist auf diesem System nicht vorhanden", errBadRequest))
		return
	}

	b := make([]byte, 6)
	rand.Read(b)
	id := hex.EncodeToString(b)
	dir := filepath.Join(pkgDir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fail(w, err)
		return
	}
	os.WriteFile(filepath.Join(dir, "name"), []byte(name), 0o600)
	pkg := filepath.Join(dir, name)
	f, err := os.Create(pkg)
	if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, pkgMaxSize)
	n, err := io.Copy(f, r.Body)
	f.Close()
	if err == nil && n < 64 {
		err = errors.New("leere Datei")
	}
	if err == nil {
		err = checkIPK(pkg)
	}
	if err != nil {
		os.RemoveAll(dir)
		fail(w, fmt.Errorf("%w: %v", errBadRequest, err))
		return
	}

	logf := filepath.Join(dir, "output.log")
	exitf := filepath.Join(dir, "exit")
	var cmd *exec.Cmd
	if opkg == "" {
		// demo: pretend to install
		cmd = exec.Command("sh", "-c", `{ echo "Installing $(basename "$1") (demo) on root"; sleep 2; echo "Configuring package."; } > "$2" 2>&1; echo 0 > "$3"`, "sh", pkg, logf, exitf)
	} else {
		flags := ""
		if r.URL.Query().Get("reinstall") == "1" {
			flags = "--force-reinstall"
		}
		cmd = exec.Command("sh", "-c", `opkg install $4 "$1" > "$2" 2>&1; echo $? > "$3"`, "sh", pkg, logf, exitf, flags)
	}
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		os.RemoveAll(dir)
		fail(w, err)
		return
	}
	go cmd.Wait()
	go prunePkgJobs()
	writeJSON(w, 200, map[string]string{"id": id})
}

// checkIPK accepts ar archives (the usual format) and gzip'd tars (older
// OpenEmbedded builds) and rejects everything else before opkg sees it.
func checkIPK(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 8)
	if _, err := io.ReadFull(f, head); err != nil {
		return errors.New("Datei zu kurz")
	}
	if string(head) == "!<arch>\n" || (head[0] == 0x1f && head[1] == 0x8b) {
		return nil
	}
	return errors.New("das ist kein .ipk-Paket")
}

func readPkgJob(id string, withOutput bool) (*pkgJob, error) {
	dir := filepath.Join(pkgDir, id)
	st, err := os.Stat(filepath.Join(dir, "name"))
	if err != nil {
		return nil, err
	}
	name, _ := os.ReadFile(filepath.Join(dir, "name"))
	j := &pkgJob{ID: id, File: string(name), Started: st.ModTime(), State: "running"}
	if b, err := os.ReadFile(filepath.Join(dir, "exit")); err == nil {
		if c, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			j.ExitCode = &c
			j.State = "ok"
			if c != 0 {
				j.State = "failed"
			}
		}
	} else if time.Since(j.Started) > 30*time.Minute {
		j.State = "unknown"
	}
	if withOutput {
		if b, err := os.ReadFile(filepath.Join(dir, "output.log")); err == nil {
			if len(b) > 64<<10 {
				b = b[len(b)-64<<10:]
			}
			j.Output = string(b)
		}
	}
	return j, nil
}

func listPkgJobs() []*pkgJob {
	out := []*pkgJob{}
	es, _ := os.ReadDir(pkgDir)
	for _, e := range es {
		if !jobIDRE.MatchString(e.Name()) {
			continue
		}
		if j, err := readPkgJob(e.Name(), false); err == nil {
			out = append(out, j)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Started.After(out[b].Started) })
	return out
}

// prunePkgJobs keeps the last 10 jobs and removes the package files of
// finished ones (/tmp is RAM on most boxes).
func prunePkgJobs() {
	time.Sleep(time.Second)
	for i, j := range listPkgJobs() {
		dir := filepath.Join(pkgDir, j.ID)
		if j.State == "running" {
			continue
		}
		if i >= 10 {
			os.RemoveAll(dir)
			continue
		}
		if j.File != "" {
			os.Remove(filepath.Join(dir, j.File))
		}
	}
}
