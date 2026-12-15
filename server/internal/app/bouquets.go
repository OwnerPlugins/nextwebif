package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/bouquet"
)

var errNoStore = errors.New("Der Bouquet-Editor ist nur verfügbar, wenn NextWebif direkt auf dem Receiver läuft (Einstellungsordner nicht gefunden)")

func (s *Server) bouquetRoutes() {
	m := s.mux
	need := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.Store == nil || !s.Store.Available() {
				writeJSON(w, http.StatusServiceUnavailable, apiError{Error: errNoStore.Error()})
				return
			}
			h(w, r)
		}
	}
	m.HandleFunc("GET /api/bq", need(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Store.List()
		ok(w, v, err)
	}))
	m.HandleFunc("GET /api/bq/catalog", need(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Store.Catalog()
		ok(w, v, err)
	}))
	m.HandleFunc("GET /api/bq/file/{file}", need(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Store.Get(r.PathValue("file"))
		ok(w, v, err)
	}))
	m.HandleFunc("PUT /api/bq/file/{file}", need(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string          `json:"name"`
			Entries []bouquet.Entry `json:"entries"`
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		s.autoBackup()
		err := s.Store.Save(r.PathValue("file"), req.Name, req.Entries)
		s.afterChange(r, err, 2)
		ok(w, nil, err)
	}))
	m.HandleFunc("DELETE /api/bq/file/{file}", need(func(w http.ResponseWriter, r *http.Request) {
		s.autoBackup()
		err := s.Store.Delete(r.PathValue("file"))
		s.afterChange(r, err, 2)
		ok(w, nil, err)
	}))
	m.HandleFunc("POST /api/bq", need(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name  string `json:"name"`
			Radio bool   `json:"radio"`
		}
		if err := decode(r, &req); err != nil || req.Name == "" {
			fail(w, errBadRequest)
			return
		}
		file, err := s.Store.Create(req.Name, req.Radio)
		s.afterChange(r, err, 2)
		ok(w, map[string]string{"file": file}, err)
	}))
	m.HandleFunc("PUT /api/bq/order", need(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Radio bool     `json:"radio"`
			Files []string `json:"files"`
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		s.autoBackup()
		err := s.Store.Reorder(req.Radio, req.Files)
		s.afterChange(r, err, 2)
		ok(w, nil, err)
	}))
	m.HandleFunc("PUT /api/bq/hidden", need(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			File   string `json:"file"`
			Hidden bool   `json:"hidden"`
		}
		if err := decode(r, &req); err != nil {
			fail(w, err)
			return
		}
		err := s.Store.SetHidden(req.File, req.Hidden)
		s.afterChange(r, err, 2)
		ok(w, nil, err)
	}))
	m.HandleFunc("POST /api/bq/reload", func(w http.ResponseWriter, r *http.Request) {
		c, cancel := ctx(r)
		defer cancel()
		ok(w, nil, s.E2.ReloadServices(c, 0))
	})

	// backups
	m.HandleFunc("GET /api/bq/backups", need(func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Store.Backups()
		ok(w, v, err)
	}))
	m.HandleFunc("POST /api/bq/backups", need(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Label string `json:"label"`
		}
		_ = decode(r, &req)
		name, err := s.Store.Backup(req.Label)
		ok(w, map[string]string{"name": name}, err)
	}))
	m.HandleFunc("GET /api/bq/backups/{name}", need(func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Store.BackupPath(r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", r.PathValue("name")))
		http.ServeFile(w, r, p)
	}))
	m.HandleFunc("DELETE /api/bq/backups/{name}", need(func(w http.ResponseWriter, r *http.Request) {
		ok(w, nil, s.Store.DeleteBackup(r.PathValue("name")))
	}))
	m.HandleFunc("POST /api/bq/backups/{name}/restore", need(func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Store.BackupPath(r.PathValue("name"))
		if err != nil {
			fail(w, err)
			return
		}
		f, err := os.Open(p)
		if err != nil {
			fail(w, err)
			return
		}
		defer f.Close()
		n, err := s.Store.Restore(f)
		s.afterChange(r, err, 0)
		ok(w, map[string]int{"files": n}, err)
	}))
	m.HandleFunc("GET /api/bq/export", need(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "enigma2-settings-"+time.Now().Format("20060102-1504")+".tar.gz"))
		_ = s.Store.WriteArchive(w)
	}))
	m.HandleFunc("POST /api/bq/import", need(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		n, err := s.Store.Restore(r.Body)
		s.afterChange(r, err, 0)
		ok(w, map[string]int{"files": n}, err)
	}))
}

// autoBackup takes at most one automatic backup every 15 minutes before
// changes are written.
func (s *Server) autoBackup() {
	s.backupM.Lock()
	defer s.backupM.Unlock()
	if time.Since(s.lastBak) < 15*time.Minute {
		return
	}
	if _, err := s.Store.Backup("auto"); err == nil {
		s.lastBak = time.Now()
	}
}

// afterChange lets enigma2 reload its service lists so the change is visible
// on the TV immediately.
func (s *Server) afterChange(r *http.Request, err error, mode int) {
	if err != nil || !s.Cfg.AutoReload {
		return
	}
	go func() {
		c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = s.E2.ReloadServices(c, mode)
	}()
}
