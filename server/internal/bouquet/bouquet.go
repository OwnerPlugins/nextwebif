package bouquet

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Entry types inside a bouquet.
const (
	TypeService     = "service"
	TypeMarker      = "marker"
	TypeSpacer      = "spacer"
	TypeSubBouquet  = "subbouquet"
	TypeAlternative = "alternative"
	TypeStream      = "stream" // IPTV (4097:/5001:/5002: or URL in ref)
	TypeOther       = "other"
)

type Entry struct {
	Type string `json:"type"`
	Ref  string `json:"ref"`
	// Name is the display name. For services it is the lamedb name unless
	// Custom is set (written as #DESCRIPTION).
	Name   string `json:"name"`
	Custom bool   `json:"custom,omitempty"`
	// Extra lines that followed the #SERVICE line and that we do not interpret
	// (kept verbatim so nothing is lost).
	Extra []string `json:"extra,omitempty"`

	// Enriched, read-only fields for the UI.
	Provider string `json:"provider,omitempty"`
	Orbital  string `json:"orbital,omitempty"`
	Quality  string `json:"quality,omitempty"`
	Crypted  bool   `json:"crypted,omitempty"`
	Missing  bool   `json:"missing,omitempty"` // service not found in lamedb
}

type Bouquet struct {
	File    string  `json:"file"`
	Name    string  `json:"name"`
	Radio   bool    `json:"radio"`
	Hidden  bool    `json:"hidden,omitempty"`
	Entries []Entry `json:"entries"`
}

var fromBouquetRE = regexp.MustCompile(`FROM BOUQUET "([^"]+)"`)

func classifyRef(ref string) string {
	p := strings.SplitN(ref, ":", 3)
	if len(p) < 2 {
		return TypeOther
	}
	if p[0] == "4097" || p[0] == "5001" || p[0] == "5002" || p[0] == "8193" || strings.Contains(ref, "%3a//") || strings.Contains(ref, "%3A//") {
		return TypeStream
	}
	switch p[1] {
	case "64":
		return TypeMarker
	case "320", "832":
		return TypeSpacer
	case "7":
		return TypeSubBouquet
	case "134":
		return TypeAlternative
	case "0":
		return TypeService
	}
	return TypeOther
}

// markerText returns the text that enigma2 shows for a marker ref
// "1:64:1:0:0:0:0:0:0:0::Text".
func markerText(ref string) string {
	p := strings.SplitN(ref, ":", 12)
	if len(p) == 12 {
		return p[11]
	}
	return ""
}

func ParseFile(path string) (*Bouquet, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := &Bouquet{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 256*1024), 4*1024*1024)
	var cur *Entry
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.HasPrefix(line, "#NAME "):
			b.Name = strings.TrimSpace(line[6:])
		case strings.HasPrefix(line, "#SERVICE "), strings.HasPrefix(line, "#SERVICE: "):
			ref := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "#SERVICE:"), "#SERVICE"))
			e := Entry{Ref: ref, Type: classifyRef(ref)}
			if e.Type == TypeMarker {
				e.Name = markerText(ref)
			}
			b.Entries = append(b.Entries, e)
			cur = &b.Entries[len(b.Entries)-1]
		case strings.HasPrefix(line, "#DESCRIPTION"):
			if cur != nil {
				d := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "#DESCRIPTION:"), "#DESCRIPTION"))
				cur.Name = d
				if cur.Type != TypeMarker {
					cur.Custom = true
				}
			}
		case strings.TrimSpace(line) == "":
		default:
			if cur != nil {
				cur.Extra = append(cur.Extra, line)
			}
		}
	}
	return b, sc.Err()
}

func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

// Serialize renders the bouquet in enigma2 format.
func (b *Bouquet) Serialize() []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "#NAME %s\n", cleanText(b.Name))
	markerN := 1
	for _, e := range b.Entries {
		ref := e.Ref
		switch e.Type {
		case TypeMarker:
			txt := cleanText(e.Name)
			// renumber markers so every marker has a unique index
			ref = fmt.Sprintf("1:64:%d:0:0:0:0:0:0:0::%s", markerN, txt)
			markerN++
			fmt.Fprintf(&sb, "#SERVICE %s\n#DESCRIPTION %s\n", ref, txt)
			continue
		case TypeSpacer:
			fmt.Fprintf(&sb, "#SERVICE %s\n", ref)
			continue
		}
		fmt.Fprintf(&sb, "#SERVICE %s\n", ref)
		if e.Custom && e.Name != "" {
			fmt.Fprintf(&sb, "#DESCRIPTION %s\n", cleanText(e.Name))
		}
		for _, x := range e.Extra {
			sb.WriteString(x + "\n")
		}
	}
	return []byte(sb.String())
}

// SubBouquetFile returns the referenced file of a FROM BOUQUET entry.
func SubBouquetFile(ref string) string {
	if m := fromBouquetRE.FindStringSubmatch(ref); m != nil {
		return m[1]
	}
	return ""
}

func IndexRef(file string, radio bool) string {
	t := 1
	if radio {
		t = 2
	}
	return fmt.Sprintf(`1:7:%d:0:0:0:0:0:0:0:FROM BOUQUET "%s" ORDER BY bouquet`, t, file)
}
