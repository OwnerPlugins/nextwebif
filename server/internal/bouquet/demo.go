package bouquet

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DemoService describes a channel of the built-in demo service list.
type DemoService struct {
	Name, Provider  string
	SID, TSID, ONID int
	NS              uint32
	Type            int
	Crypted         bool
	FreqKHz         int
	Genre           string // used by the mock EPG
}

const (
	ns192 = 0x00C00000
	ns130 = 0x00820000
	ns420 = 0x01A40000
)

var DemoServices = []DemoService{
	{"Das Erste HD", "ARD", 0x283D, 0x3FB, 1, ns192, 25, false, 11494000, "ard"},
	{"ZDF HD", "ZDFvision", 0x2B66, 0x3F9, 1, ns192, 25, false, 11362000, "zdf"},
	{"arte HD", "ARD", 0x283E, 0x3FB, 1, ns192, 25, false, 11494000, "doku"},
	{"3sat HD", "ZDFvision", 0x2B7A, 0x3F9, 1, ns192, 25, false, 11362000, "doku"},
	{"ZDFneo HD", "ZDFvision", 0x2B7B, 0x3F9, 1, ns192, 25, false, 11362000, "serie"},
	{"ONE HD", "ARD", 0x2841, 0x3FB, 1, ns192, 25, false, 11494000, "serie"},
	{"tagesschau24 HD", "ARD", 0x2843, 0x3FB, 1, ns192, 25, false, 11494000, "news"},
	{"phoenix HD", "ARD", 0x2844, 0x3FB, 1, ns192, 25, false, 11494000, "news"},
	{"KiKA HD", "ZDFvision", 0x2B98, 0x3F9, 1, ns192, 25, false, 11362000, "kids"},
	{"WDR HD Köln", "ARD", 0x2EE7, 0x3F5, 1, ns192, 25, false, 12421000, "regio"},
	{"BR Fernsehen Süd HD", "ARD", 0x2855, 0x401, 1, ns192, 25, false, 11582000, "regio"},
	{"NDR FS HH HD", "ARD", 0x2EF5, 0x3FD, 1, ns192, 25, false, 12109000, "regio"},
	{"RTL HD", "CBC", 0x2EE3, 0x441, 1, ns192, 25, true, 10832000, "show"},
	{"SAT.1 HD", "ProSiebenSat.1", 0xEF10, 0x421, 1, ns192, 25, true, 11464000, "show"},
	{"ProSieben HD", "ProSiebenSat.1", 0xEF11, 0x421, 1, ns192, 25, true, 11464000, "film"},
	{"VOX HD", "CBC", 0x2EF4, 0x441, 1, ns192, 25, true, 10832000, "show"},
	{"kabel eins HD", "ProSiebenSat.1", 0xEF14, 0x421, 1, ns192, 25, true, 11464000, "film"},
	{"RTLZWEI HD", "RTL2", 0x2F1C, 0x441, 1, ns192, 25, true, 10832000, "show"},
	{"RTL", "CBC", 0x2EE3 + 0x1000, 0x3EF, 1, ns192, 1, false, 12187000, "show"},
	{"SAT.1", "ProSiebenSat.1", 0x4461, 0x3F2, 1, ns192, 1, false, 12544000, "show"},
	{"ProSieben", "ProSiebenSat.1", 0x445D, 0x3F2, 1, ns192, 1, false, 12544000, "film"},
	{"n-tv", "CBC", 0x2F1F, 0x3EF, 1, ns192, 1, false, 12187000, "news"},
	{"WELT", "WeltN24", 0x2F2A, 0x3EF, 1, ns192, 1, false, 12187000, "news"},
	{"DMAX", "Discovery", 0x3200, 0x3FC, 1, ns192, 1, false, 12480000, "doku"},
	{"Sport1", "Sport1", 0x384, 0x21, 1, ns192, 1, false, 12480000, "sport"},
	{"Eurosport 1", "Discovery", 0x2E30, 0x3EE, 1, ns192, 1, false, 12226000, "sport"},
	{"Pearl TV UHD", "Pearl", 0x32, 0x3F1, 1, ns192, 31, false, 10994000, "show"},
	{"Rai 1 HD", "RAI", 0x3E0D, 0x1680, 0x13E, ns130, 25, false, 10992000, "show"},
	{"TV5MONDE Europe", "GlobeCast", 0x2BD5, 0x1450, 0x13E, ns130, 1, false, 12597000, "news"},
	{"TRT 1 HD", "TRT", 0x1F42, 0x1388, 0x46, ns420, 25, false, 11958000, "dizi"},
	{"TRT Haber HD", "TRT", 0x1F45, 0x1388, 0x46, ns420, 25, false, 11958000, "news"},
	{"Show TV", "Ciner", 0x2EE1, 0x2710, 0x46, ns420, 25, false, 12245000, "dizi"},
	{"ATV HD", "Turkuvaz", 0x2EE2, 0x2710, 0x46, ns420, 25, false, 12245000, "dizi"},
	{"Kanal D HD", "Demirören", 0x2EE3, 0x2711, 0x46, ns420, 25, false, 12245000, "dizi"},
	{"Star TV HD", "Doğuş", 0x2EE4, 0x2711, 0x46, ns420, 25, false, 12245000, "dizi"},
	{"NTV HD", "Doğuş", 0x2EE5, 0x2711, 0x46, ns420, 25, false, 12245000, "news"},
	{"Bayern 3", "ARD", 0x6DCB, 0x445, 1, ns192, 2, false, 12266000, "radio"},
	{"SWR3", "ARD", 0x7031, 0x445, 1, ns192, 2, false, 12266000, "radio"},
	{"1LIVE", "ARD", 0x7038, 0x445, 1, ns192, 2, false, 12266000, "radio"},
	{"Deutschlandfunk", "ARD", 0x6D66, 0x445, 1, ns192, 2, false, 12266000, "radio"},
	{"NDR 2", "ARD", 0x6D69, 0x445, 1, ns192, 2, false, 12266000, "radio"},
	{"TRT FM", "TRT", 0x1F60, 0x1388, 0x46, ns420, 2, false, 11958000, "radio"},
}

func (d DemoService) Ref() string {
	return fmt.Sprintf("1:0:%X:%X:%X:%X:%X:0:0:0:", d.Type, d.SID, d.TSID, d.ONID, d.NS)
}

func demoByName(name string) DemoService {
	for _, d := range DemoServices {
		if d.Name == name {
			return d
		}
	}
	panic("demo service not found: " + name)
}

func demoBouquet(name string, items ...string) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, "#NAME %s\n", name)
	m := 1
	for _, it := range items {
		if strings.HasPrefix(it, "--") {
			t := strings.TrimSpace(strings.TrimPrefix(it, "--"))
			fmt.Fprintf(&sb, "#SERVICE 1:64:%d:0:0:0:0:0:0:0::%s\n#DESCRIPTION %s\n", m, t, t)
			m++
			continue
		}
		fmt.Fprintf(&sb, "#SERVICE %s\n", demoByName(it).Ref())
	}
	return []byte(sb.String())
}

// WriteDemoSettings creates a realistic enigma2 settings directory.
func WriteDemoSettings(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var l strings.Builder
	l.WriteString("eDVB services /5/\n# Demo-Datenbank von NextWebif\n")
	tps := map[string]bool{}
	for _, d := range DemoServices {
		k := fmt.Sprintf("%08x:%04x:%04x", d.NS, d.TSID, d.ONID)
		if !tps[k] {
			tps[k] = true
			pos := int(d.NS >> 16)
			fmt.Fprintf(&l, "t:%s,s:%d:27500000:0:0:%d:2:0:1:0:0:2\n", k, d.FreqKHz, pos)
		}
	}
	for _, d := range DemoServices {
		extra := "p:" + d.Provider
		if d.Crypted {
			extra += ",C:0098,C:1830"
		}
		fmt.Fprintf(&l, "s:%04x:%08x:%04x:%04x:%d:0,\"%s\",%s\n", d.SID, d.NS, d.TSID, d.ONID, d.Type, d.Name, extra)
	}
	files := map[string][]byte{
		"lamedb5": []byte(l.String()),
		"bouquets.tv": []byte("#NAME User - bouquets (TV)\n" +
			"#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.favourites.tv\" ORDER BY bouquet\n" +
			"#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.deutschland_hd.tv\" ORDER BY bouquet\n" +
			"#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.tuerkiye.tv\" ORDER BY bouquet\n" +
			"#SERVICE 1:7:1:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.sport.tv\" ORDER BY bouquet\n"),
		"bouquets.radio": []byte("#NAME User - bouquets (Radio)\n" +
			"#SERVICE 1:7:2:0:0:0:0:0:0:0:FROM BOUQUET \"userbouquet.favourites.radio\" ORDER BY bouquet\n"),
		"userbouquet.favourites.tv": demoBouquet("Favoriten (TV)",
			"-- Öffentlich-Rechtlich", "Das Erste HD", "ZDF HD", "arte HD", "3sat HD", "phoenix HD",
			"-- Privat", "RTL HD", "SAT.1 HD", "ProSieben HD", "VOX HD", "kabel eins HD",
			"-- Türkiye", "TRT 1 HD", "Show TV"),
		"userbouquet.deutschland_hd.tv": demoBouquet("Deutschland HD",
			"Das Erste HD", "ZDF HD", "arte HD", "3sat HD", "ZDFneo HD", "ONE HD", "tagesschau24 HD", "phoenix HD",
			"KiKA HD", "WDR HD Köln", "BR Fernsehen Süd HD", "NDR FS HH HD", "RTL HD", "SAT.1 HD", "ProSieben HD",
			"VOX HD", "kabel eins HD", "RTLZWEI HD", "Pearl TV UHD"),
		"userbouquet.tuerkiye.tv": demoBouquet("Türkiye",
			"TRT 1 HD", "TRT Haber HD", "Show TV", "ATV HD", "Kanal D HD", "Star TV HD", "NTV HD"),
		"userbouquet.sport.tv":         demoBouquet("Sport & News", "Sport1", "Eurosport 1", "-- News", "n-tv", "WELT", "tagesschau24 HD"),
		"userbouquet.favourites.radio": demoBouquet("Favoriten (Radio)", "Bayern 3", "SWR3", "1LIVE", "Deutschlandfunk", "NDR 2", "TRT FM"),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
