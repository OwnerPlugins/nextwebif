package bouquet

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Store gives safe, concurrent access to the bouquet files of one enigma2
// settings directory (normally /etc/enigma2).
type Store struct {
	Dir       string
	BackupDir string

	mu       sync.Mutex
	catalog  []CatalogService
	catIndex map[string]int
	catStamp time.Time
}

func NewStore(dir, backupDir string) *Store {
	return &Store{Dir: dir, BackupDir: backupDir}
}

var ErrInvalidFile = errors.New("invalid bouquet file name")

var validFileRE = regexp.MustCompile(`^userbouquet\.[A-Za-z0-9_.\-]+\.(tv|radio)$`)

func validFile(name string) bool {
	return validFileRE.MatchString(name) && !strings.Contains(name, "..")
}

func (s *Store) path(name string) string { return filepath.Join(s.Dir, name) }

// Available reports whether the settings directory looks like an enigma2 one.
func (s *Store) Available() bool {
	_, err := os.Stat(s.path("bouquets.tv"))
	return err == nil
}

// ---- catalog (lamedb) ----

func (s *Store) lamedbStamp() time.Time {
	for _, n := range []string{"lamedb5", "lamedb"} {
		if st, err := os.Stat(s.path(n)); err == nil {
			return st.ModTime()
		}
	}
	return time.Time{}
}

func (s *Store) loadCatalogLocked() error {
	stamp := s.lamedbStamp()
	if s.catalog != nil && stamp.Equal(s.catStamp) {
		return nil
	}
	cat, err := LoadLamedb(s.Dir)
	if err != nil {
		return err
	}
	sort.SliceStable(cat, func(i, j int) bool {
		return strings.ToLower(cat[i].Name) < strings.ToLower(cat[j].Name)
	})
	idx := make(map[string]int, len(cat))
	for i, c := range cat {
		idx[KeyFromRef(c.Ref)] = i
	}
	s.catalog, s.catIndex, s.catStamp = cat, idx, stamp
	return nil
}

type CatalogEntry struct {
	CatalogService
	Bouquets []string `json:"bouquets,omitempty"`
}

// Catalog returns all services from lamedb with the bouquets they appear in.
func (s *Store) Catalog() ([]CatalogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadCatalogLocked(); err != nil {
		return nil, err
	}
	usage := map[string][]string{}
	for _, radio := range []bool{false, true} {
		idx, _ := s.readIndexLocked(radio)
		for _, e := range idx.Entries {
			f := SubBouquetFile(e.Ref)
			if f == "" {
				continue
			}
			b, err := ParseFile(s.path(f))
			if err != nil {
				continue
			}
			for _, be := range b.Entries {
				if be.Type == TypeService {
					k := KeyFromRef(be.Ref)
					usage[k] = append(usage[k], f)
				}
			}
		}
	}
	out := make([]CatalogEntry, len(s.catalog))
	for i, c := range s.catalog {
		out[i] = CatalogEntry{CatalogService: c, Bouquets: usage[KeyFromRef(c.Ref)]}
	}
	return out, nil
}

func (s *Store) enrichLocked(b *Bouquet) {
	_ = s.loadCatalogLocked()
	for i := range b.Entries {
		e := &b.Entries[i]
		if e.Type != TypeService {
			continue
		}
		if ci, ok := s.catIndex[KeyFromRef(e.Ref)]; ok {
			c := s.catalog[ci]
			if !e.Custom {
				e.Name = c.Name
			}
			e.Provider, e.Orbital, e.Quality, e.Crypted = c.Provider, c.Orbital, c.Quality, c.Crypted
		} else {
			e.Missing = true
			if e.Name == "" {
				e.Name = "(unbekannt) " + e.Ref
			}
		}
	}
}

// ---- index files (bouquets.tv / bouquets.radio) ----

func indexName(radio bool) string {
	if radio {
		return "bouquets.radio"
	}
	return "bouquets.tv"
}

func (s *Store) readIndexLocked(radio bool) (*Bouquet, error) {
	b, err := ParseFile(s.path(indexName(radio)))
	if err != nil {
		return nil, err
	}
	b.Radio = radio
	return b, nil
}

func isHiddenRef(ref string) bool {
	p := strings.SplitN(ref, ":", 3)
	return len(p) >= 2 && p[1] == "519"
}

func setHiddenRef(ref string, hidden bool) string {
	p := strings.SplitN(ref, ":", 3)
	if len(p) < 3 {
		return ref
	}
	if hidden {
		p[1] = "519"
	} else {
		p[1] = "7"
	}
	return strings.Join(p, ":")
}

type Summary struct {
	File   string `json:"file"`
	Name   string `json:"name"`
	Count  int    `json:"count"`
	Hidden bool   `json:"hidden,omitempty"`
	Radio  bool   `json:"radio"`
}

func (s *Store) List() (map[string][]Summary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := map[string][]Summary{"tv": {}, "radio": {}}
	for _, radio := range []bool{false, true} {
		idx, err := s.readIndexLocked(radio)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		key := "tv"
		if radio {
			key = "radio"
		}
		for _, e := range idx.Entries {
			f := SubBouquetFile(e.Ref)
			if f == "" {
				continue
			}
			sum := Summary{File: f, Hidden: isHiddenRef(e.Ref), Radio: radio}
			if b, err := ParseFile(s.path(f)); err == nil {
				sum.Name = b.Name
				for _, be := range b.Entries {
					if be.Type == TypeService || be.Type == TypeStream || be.Type == TypeAlternative {
						sum.Count++
					}
				}
			} else {
				sum.Name = f + " (fehlt)"
			}
			res[key] = append(res[key], sum)
		}
	}
	return res, nil
}

func (s *Store) Get(file string) (*Bouquet, error) {
	if !validFile(file) {
		return nil, ErrInvalidFile
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := ParseFile(s.path(file))
	if err != nil {
		return nil, err
	}
	b.File = file
	b.Radio = strings.HasSuffix(file, ".radio")
	s.enrichLocked(b)
	return b, nil
}

func atomicWrite(path string, data []byte) error {
	tmp := path + ".nwtmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Save replaces name and entries of an existing bouquet.
func (s *Store) Save(file, name string, entries []Entry) error {
	if !validFile(file) {
		return ErrInvalidFile
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.path(file)); err != nil {
		return err
	}
	// Normalise entry types from refs (do not trust the client blindly).
	clean := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if e.Type != TypeMarker {
			if strings.TrimSpace(e.Ref) == "" || strings.ContainsAny(e.Ref, "\n\r") {
				continue
			}
			e.Type = classifyRef(e.Ref)
		}
		clean = append(clean, e)
	}
	b := &Bouquet{Name: name, Entries: clean}
	return atomicWrite(s.path(file), b.Serialize())
}

func slug(name string) string {
	var sb strings.Builder
	repl := map[rune]string{'ä': "ae", 'ö': "oe", 'ü': "ue", 'ß': "ss", 'Ä': "ae", 'Ö': "oe", 'Ü': "ue",
		'ç': "c", 'ğ': "g", 'ı': "i", 'ş': "s", 'İ': "i", 'Ç': "c", 'Ş': "s", 'Ğ': "g"}
	for _, r := range name {
		if v, ok := repl[r]; ok {
			sb.WriteString(v)
			continue
		}
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			sb.WriteRune(unicode.ToLower(r))
		default:
			sb.WriteRune('_')
		}
	}
	out := strings.Trim(regexp.MustCompile(`_+`).ReplaceAllString(sb.String(), "_"), "_")
	if out == "" {
		out = "bouquet"
	}
	return out
}

// Create adds a new empty bouquet at the end of the index and returns its file.
func (s *Store) Create(name string, radio bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ext := "tv"
	if radio {
		ext = "radio"
	}
	base := "userbouquet." + slug(name)
	file := base + "." + ext
	for i := 2; ; i++ {
		if _, err := os.Stat(s.path(file)); os.IsNotExist(err) {
			break
		}
		file = fmt.Sprintf("%s_%d.%s", base, i, ext)
	}
	b := &Bouquet{Name: name}
	if err := atomicWrite(s.path(file), b.Serialize()); err != nil {
		return "", err
	}
	idx, err := s.readIndexLocked(radio)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", err
		}
		idx = &Bouquet{Name: map[bool]string{false: "User - bouquets (TV)", true: "User - bouquets (Radio)"}[radio]}
	}
	idx.Entries = append(idx.Entries, Entry{Type: TypeSubBouquet, Ref: IndexRef(file, radio)})
	return file, atomicWrite(s.path(indexName(radio)), idx.Serialize())
}

func (s *Store) Delete(file string) error {
	if !validFile(file) {
		return ErrInvalidFile
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	radio := strings.HasSuffix(file, ".radio")
	idx, err := s.readIndexLocked(radio)
	if err != nil {
		return err
	}
	kept := idx.Entries[:0]
	for _, e := range idx.Entries {
		if SubBouquetFile(e.Ref) != file {
			kept = append(kept, e)
		}
	}
	idx.Entries = kept
	if err := atomicWrite(s.path(indexName(radio)), idx.Serialize()); err != nil {
		return err
	}
	// keep the file around as *.del (enigma2 ignores it); backups cover the rest
	return os.Rename(s.path(file), s.path(file+".del"))
}

// Reorder rewrites the index in the given order. Unknown index entries are
// appended in their previous order so nothing gets lost.
func (s *Store) Reorder(radio bool, files []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, err := s.readIndexLocked(radio)
	if err != nil {
		return err
	}
	byFile := map[string]Entry{}
	for _, e := range idx.Entries {
		if f := SubBouquetFile(e.Ref); f != "" {
			byFile[f] = e
		}
	}
	var out []Entry
	seen := map[string]bool{}
	for _, f := range files {
		if e, ok := byFile[f]; ok && !seen[f] {
			out = append(out, e)
			seen[f] = true
		}
	}
	for _, e := range idx.Entries {
		f := SubBouquetFile(e.Ref)
		if f == "" || !seen[f] {
			out = append(out, e)
		}
	}
	idx.Entries = out
	return atomicWrite(s.path(indexName(radio)), idx.Serialize())
}

func (s *Store) SetHidden(file string, hidden bool) error {
	if !validFile(file) {
		return ErrInvalidFile
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	radio := strings.HasSuffix(file, ".radio")
	idx, err := s.readIndexLocked(radio)
	if err != nil {
		return err
	}
	for i, e := range idx.Entries {
		if SubBouquetFile(e.Ref) == file {
			idx.Entries[i].Ref = setHiddenRef(e.Ref, hidden)
		}
	}
	return atomicWrite(s.path(indexName(radio)), idx.Serialize())
}

// ---- backups ----

func backupable(name string) bool {
	switch name {
	case "lamedb", "lamedb5", "bouquets.tv", "bouquets.radio", "blacklist", "whitelist", "satellites.xml":
		return true
	}
	return validFile(name)
}

type BackupInfo struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

// WriteArchive writes a tar.gz with all service list files to w.
func (s *Store) WriteArchive(w io.Writer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeArchiveLocked(w)
}

func (s *Store) writeArchiveLocked(w io.Writer) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !backupable(de.Name()) {
			continue
		}
		data, err := os.ReadFile(s.path(de.Name()))
		if err != nil {
			return err
		}
		if err := tw.WriteHeader(&tar.Header{Name: de.Name(), Mode: 0o644, Size: int64(len(data)), ModTime: time.Now()}); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

func (s *Store) Backup(label string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backupLocked(label)
}

func (s *Store) backupLocked(label string) (string, error) {
	if err := os.MkdirAll(s.BackupDir, 0o755); err != nil {
		return "", err
	}
	name := "settings-" + time.Now().Format("20060102-150405")
	if label != "" {
		name += "-" + slug(label)
	}
	name += ".tar.gz"
	f, err := os.Create(filepath.Join(s.BackupDir, name))
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := s.writeArchiveLocked(f); err != nil {
		return "", err
	}
	s.pruneLocked(30)
	return name, nil
}

func (s *Store) pruneLocked(keep int) {
	list, _ := s.backupsLocked()
	for i, b := range list {
		if i >= keep && strings.Contains(b.Name, "-auto") {
			os.Remove(filepath.Join(s.BackupDir, b.Name))
		}
	}
}

func (s *Store) backupsLocked() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.BackupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []BackupInfo{}, nil
		}
		return nil, err
	}
	out := []BackupInfo{}
	for _, de := range entries {
		if !strings.HasSuffix(de.Name(), ".tar.gz") {
			continue
		}
		if info, err := de.Info(); err == nil {
			out = append(out, BackupInfo{Name: de.Name(), Size: info.Size(), Created: info.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func (s *Store) Backups() ([]BackupInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.backupsLocked()
}

func (s *Store) BackupPath(name string) (string, error) {
	if strings.ContainsAny(name, "/\\") || !strings.HasSuffix(name, ".tar.gz") {
		return "", ErrInvalidFile
	}
	return filepath.Join(s.BackupDir, name), nil
}

func (s *Store) DeleteBackup(name string) error {
	p, err := s.BackupPath(name)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Restore extracts an archive (backup or uploaded) into the settings dir.
// An automatic backup of the current state is taken first. Only service list
// files are accepted.
func (s *Store) Restore(r io.Reader) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.backupLocked("vor-wiederherstellung-auto"); err != nil {
		return 0, err
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return n, err
		}
		name := filepath.Base(h.Name)
		if h.Typeflag != tar.TypeReg || !backupable(name) || h.Size > 64<<20 {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, 64<<20))
		if err != nil {
			return n, err
		}
		if err := atomicWrite(s.path(name), data); err != nil {
			return n, err
		}
		n++
	}
	s.catalog = nil
	return n, nil
}
