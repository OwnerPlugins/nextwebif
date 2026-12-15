// Package bouquet reads and writes enigma2 service lists: lamedb / lamedb5
// and bouquets.tv / bouquets.radio / userbouquet.*.
package bouquet

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CatalogService is one entry of the receiver's service database (lamedb).
type CatalogService struct {
	Ref      string `json:"ref"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Kind     string `json:"kind"`    // tv | radio | data
	Quality  string `json:"quality"` // sd | hd | uhd
	Orbital  string `json:"orbital"` // e.g. 19.2E, DVB-C, DVB-T
	SID      int    `json:"sid"`
	Crypted  bool   `json:"crypted"`
	FreqMHz  int    `json:"freq,omitempty"`
}

// serviceKey normalises a reference to sid:tsid:onid:ns (lowercase, no padding)
// so references from bouquets and lamedb can be matched.
func serviceKey(sid, tsid, onid, ns string) string {
	n := func(s string) string {
		s = strings.TrimLeft(strings.ToLower(strings.TrimSpace(s)), "0")
		if s == "" {
			return "0"
		}
		return s
	}
	return n(sid) + ":" + n(tsid) + ":" + n(onid) + ":" + n(ns)
}

// KeyFromRef extracts the lookup key from a service reference like
// 1:0:19:283D:3FB:1:C00000:0:0:0:
func KeyFromRef(ref string) string {
	p := strings.Split(ref, ":")
	if len(p) < 7 {
		return ""
	}
	return serviceKey(p[3], p[4], p[5], p[6])
}

func hexs(s string) string {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 16, 64)
	if err != nil {
		return strings.ToUpper(strings.TrimLeft(s, "0"))
	}
	return strings.ToUpper(strconv.FormatUint(v, 16))
}

func makeRef(stype int, sid, tsid, onid, ns string) string {
	return fmt.Sprintf("1:0:%X:%s:%s:%s:%s:0:0:0:", stype, hexs(sid), hexs(tsid), hexs(onid), hexs(ns))
}

// Kind/quality from DVB service_type (EN 300 468 + enigma2 conventions).
func classify(stype int) (kind, quality string) {
	switch stype {
	case 2, 10:
		return "radio", ""
	case 0x11, 0x19:
		return "tv", "hd"
	case 0x1f, 0x20:
		return "tv", "uhd"
	case 1, 4, 5, 6, 0x16, 0x86, 0xc3, 0xd3:
		return "tv", "sd"
	}
	return "data", ""
}

func orbitalFromNS(ns string) string {
	v, err := strconv.ParseUint(ns, 16, 64)
	if err != nil {
		return ""
	}
	top := v >> 16
	switch top {
	case 0xFFFF:
		return "DVB-C"
	case 0xEEEE:
		return "DVB-T"
	case 0xDDDD:
		return "ATSC"
	}
	pos := int(top)
	if pos > 1800 {
		return fmt.Sprintf("%.1fW", float64(3600-pos)/10)
	}
	return fmt.Sprintf("%.1fE", float64(pos)/10)
}

type transponder struct{ freqMHz int }

// LoadLamedb parses lamedb5 (preferred) or lamedb from dir.
func LoadLamedb(dir string) ([]CatalogService, error) {
	if f, err := os.Open(filepath.Join(dir, "lamedb5")); err == nil {
		defer f.Close()
		return parseLamedb5(f)
	}
	f, err := os.Open(filepath.Join(dir, "lamedb"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseLamedb4(f)
}

func parseExtra(s *CatalogService, data string) {
	for _, part := range strings.Split(data, ",") {
		switch {
		case strings.HasPrefix(part, "p:"):
			s.Provider = part[2:]
		case strings.HasPrefix(part, "C:"):
			s.Crypted = true
		}
	}
}

func finish(s *CatalogService, stype int, sid, tsid, onid, ns string, tps map[string]transponder) {
	s.Ref = makeRef(stype, sid, tsid, onid, ns)
	s.Kind, s.Quality = classify(stype)
	s.Orbital = orbitalFromNS(ns)
	if v, err := strconv.ParseInt(sid, 16, 64); err == nil {
		s.SID = int(v)
	}
	if tp, ok := tps[serviceKey("0", tsid, onid, ns)]; ok {
		s.FreqMHz = tp.freqMHz
	}
}

func scanner(f *os.File) *bufio.Scanner {
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 4*1024*1024)
	return sc
}

func tpFreq(data string) int {
	// s:11836500:27500000:... / c:... / t:...
	parts := strings.Split(strings.TrimSpace(data), ":")
	if len(parts) >= 2 {
		if v, err := strconv.Atoi(parts[1]); err == nil {
			switch {
			case v > 100000000: // Hz (DVB-T/C)
				return v / 1000000
			case v > 100000: // kHz
				return v / 1000
			}
		}
	}
	return 0
}

func parseLamedb5(f *os.File) ([]CatalogService, error) {
	sc := scanner(f)
	tps := map[string]transponder{}
	var out []CatalogService
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "t:"):
			// t:00c00000:0021:0001,s:11836500:...
			head, data, _ := strings.Cut(line[2:], ",")
			p := strings.Split(head, ":")
			if len(p) >= 3 {
				tps[serviceKey("0", p[1], p[2], p[0])] = transponder{freqMHz: tpFreq(data)}
			}
		case strings.HasPrefix(line, "s:"):
			// s:283d:00c00000:0021:0001:25:0,"Das Erste HD",p:ARD,...
			head, rest, _ := strings.Cut(line[2:], ",")
			p := strings.Split(head, ":")
			if len(p) < 5 {
				continue
			}
			stype, _ := strconv.Atoi(p[4])
			var s CatalogService
			if strings.HasPrefix(rest, "\"") {
				end := strings.Index(rest[1:], "\"")
				if end >= 0 {
					s.Name = rest[1 : end+1]
					rest = strings.TrimPrefix(rest[end+2:], ",")
				}
			}
			parseExtra(&s, rest)
			finish(&s, stype, p[0], p[2], p[3], p[1], tps)
			out = append(out, s)
		}
	}
	return out, sc.Err()
}

func parseLamedb4(f *os.File) ([]CatalogService, error) {
	sc := scanner(f)
	tps := map[string]transponder{}
	var out []CatalogService
	section := ""
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "transponders":
			section = "t"
			continue
		case line == "services":
			section = "s"
			continue
		case line == "end":
			section = ""
			continue
		}
		switch section {
		case "t":
			p := strings.Split(line, ":")
			if len(p) >= 3 && sc.Scan() {
				data := strings.TrimSpace(sc.Text())
				tps[serviceKey("0", p[1], p[2], p[0])] = transponder{freqMHz: tpFreq(strings.Replace(data, " ", ":", 1))}
				sc.Scan() // "/"
			}
		case "s":
			p := strings.Split(line, ":")
			if len(p) < 5 {
				continue
			}
			if !sc.Scan() {
				break
			}
			name := sc.Text()
			extra := ""
			if sc.Scan() {
				extra = sc.Text()
			}
			stype, _ := strconv.Atoi(p[4])
			s := CatalogService{Name: name}
			parseExtra(&s, extra)
			finish(&s, stype, p[0], p[2], p[3], p[1], tps)
			out = append(out, s)
		}
	}
	return out, sc.Err()
}
