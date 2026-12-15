package bouquet

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTripKeepsUnknownLines(t *testing.T) {
	in := "#NAME Test (TV)\n" +
		"#SERVICE 1:64:1:0:0:0:0:0:0:0::Sport\n#DESCRIPTION Sport\n" +
		"#SERVICE 1:0:19:283D:3FB:1:C00000:0:0:0:\n" +
		"#SERVICE 1:0:19:2B66:3F9:1:C00000:0:0:0:\n#DESCRIPTION Mein ZDF\n" +
		"#SERVICE 4097:0:1:0:0:0:0:0:0:0:http%3a//example.com/live.m3u8:IPTV Kanal\n#DESCRIPTION IPTV Kanal\n" +
		"#SERVICE 1:134:1:0:0:0:0:0:0:0:FROM BOUQUET \"alternatives.x.tv\" ORDER BY bouquet\n"
	dir := t.TempDir()
	p := filepath.Join(dir, "userbouquet.test.tv")
	os.WriteFile(p, []byte(in), 0o644)
	b, err := ParseFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{TypeMarker, TypeService, TypeService, TypeStream, TypeAlternative}
	for i, e := range b.Entries {
		if e.Type != want[i] {
			t.Errorf("entry %d: type %s, want %s", i, e.Type, want[i])
		}
	}
	if !b.Entries[2].Custom || b.Entries[2].Name != "Mein ZDF" {
		t.Errorf("custom name lost: %+v", b.Entries[2])
	}
	if !bytes.Equal(b.Serialize(), []byte(in)) {
		t.Errorf("round trip differs:\n%s", b.Serialize())
	}
}

func TestStoreDemo(t *testing.T) {
	dir := t.TempDir()
	if err := WriteDemoSettings(dir); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir, filepath.Join(dir, "bak"))
	cat, err := s.Catalog()
	if err != nil || len(cat) != len(DemoServices) {
		t.Fatalf("catalog: %v %d", err, len(cat))
	}
	b, err := s.Get("userbouquet.favourites.tv")
	if err != nil {
		t.Fatal(err)
	}
	if b.Entries[1].Name != "Das Erste HD" || b.Entries[1].Quality != "hd" || b.Entries[1].Orbital != "19.2E" {
		t.Errorf("enrichment: %+v", b.Entries[1])
	}
	f, err := s.Create("Kinder & Familie", false)
	if err != nil || f != "userbouquet.kinder_familie.tv" {
		t.Fatalf("create: %v %s", err, f)
	}
	if err := s.Save(f, "Kinder", b.Entries[:3]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Backup("test"); err != nil {
		t.Fatal(err)
	}
	if err := s.Reorder(false, []string{f, "userbouquet.favourites.tv"}); err != nil {
		t.Fatal(err)
	}
	idx, _ := os.ReadFile(filepath.Join(dir, "bouquets.tv"))
	if !strings.Contains(strings.SplitN(string(idx), "\n", 3)[1], f) {
		t.Errorf("reorder failed:\n%s", idx)
	}
	if err := s.SetHidden(f, true); err != nil {
		t.Fatal(err)
	}
	l, _ := s.List()
	if !l["tv"][0].Hidden || l["tv"][0].Count != 2 {
		t.Errorf("list: %+v", l["tv"][0])
	}
	if err := s.Delete(f); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("../etc/passwd"); err != ErrInvalidFile {
		t.Error("path traversal not rejected")
	}
}

func TestLamedb4(t *testing.T) {
	dir := t.TempDir()
	db := "eDVB services /4/\ntransponders\n00c00000:0021:0001\n\ts 11836500:27500000:1:4:192:2:0\n/\nend\nservices\n283d:00c00000:0021:0001:25:0\nDas Erste HD\np:ARD,c:000065\nend\n"
	os.WriteFile(filepath.Join(dir, "lamedb"), []byte(db), 0o644)
	cat, err := LoadLamedb(dir)
	if err != nil || len(cat) != 1 {
		t.Fatal(err, cat)
	}
	c := cat[0]
	if c.Ref != "1:0:19:283D:21:1:C00000:0:0:0:" || c.Provider != "ARD" || c.FreqMHz != 11836 {
		t.Errorf("%+v", c)
	}
}
