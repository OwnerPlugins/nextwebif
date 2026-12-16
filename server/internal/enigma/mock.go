package enigma

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/bouquet"
)

// Mock simulates a receiver. Service lists come from a (demo) bouquet store so
// changes made in the bouquet editor show up everywhere.
type Mock struct {
	Store *bouquet.Store

	mu      sync.Mutex
	current string
	volume  int
	muted   bool
	standby bool
	timers  []Timer
	movies  []Movie
	config  map[string]string
}

func NewMock(store *bouquet.Store) *Mock {
	m := &Mock{Store: store, volume: 42, current: bouquet.DemoServices[0].Ref(), config: map[string]string{
		"config.usage.infobar_timeout":             "5",
		"config.usage.show_second_infobar":         "5",
		"config.usage.zap_with_ch_buttons":         "true",
		"config.usage.servicelist_cursor_behavior": "keep",
		"config.usage.multibouquet":                "true",
		"config.usage.standby_to_shutdown_timer":   "0",
		"config.usage.timeshift_path":              "/media/hdd/timeshift/",
		"config.usage.default_path":                "/media/hdd/movie/",
		"config.recording.margin_before":           "3",
		"config.recording.margin_after":            "10",
		"config.recording.filename_composition":    "standard",
		"config.av.videomode.HDMI":                 "2160p",
		"config.av.videorate.2160p":                "50Hz",
		"config.av.autores":                        "disabled",
		"config.av.aspect":                         "16:9",
		"config.av.downmix_ac3":                    "false",
		"config.av.hdmicolorspace":                 "Edid(Auto)",
		"config.av.hdmicolordepth":                 "auto",
		"config.av.hdmihdrtype":                    "auto",
		"config.audio.volume_stepsize":             "5",
		"config.osd.language":                      "de_DE",
		"config.timezone.area":                     "Europe",
		"config.timezone.val":                      "Berlin",
		"config.epg.cacheloadsched":                "false",
		"config.epg.cachesavesched":                "false",
		"config.epg.histminutes":                   "0",
		"config.misc.epgcache_filename":            "/media/hdd/epg.dat",
		"config.Nims.0.dvbs.configMode":            "simple",
		"config.Nims.0.dvbs.diseqcMode":            "diseqc_a_b",
		"config.Nims.0.dvbs.diseqcA":               "192",
		"config.Nims.0.dvbs.diseqcB":               "420",
		"config.network.wol":                       "true",
		"config.plugins.OpenWebif.port":            "80",
		"config.plugins.OpenWebif.auth":            "false",
		"config.plugins.OpenWebif.streamauth":      "false",
		"config.softcam.actCam":                    "None",
		"config.hdmicec.enabled":                   "true",
		"config.hdmicec.control_tv_standby":        "true",
		"config.hdmicec.control_tv_wakeup":         "true",
	}}
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	m.movies = []Movie{
		{Filename: "/media/hdd/movie/20261211 2015 - Das Erste HD - Tatort.ts", Title: "Tatort", Description: "Krimi aus Münster", Service: "Das Erste HD", Begin: day.Add(-48*time.Hour + 20*time.Hour + 15*time.Minute).Unix(), Length: "88:30", Size: 6_412_000_000},
		{Filename: "/media/hdd/movie/20261210 2015 - ZDF HD - Terra X.ts", Title: "Terra X", Description: "Faszination Erde", Service: "ZDF HD", Begin: day.Add(-72*time.Hour + 19*time.Hour + 30*time.Minute).Unix(), Length: "43:10", Size: 3_105_000_000},
		{Filename: "/media/hdd/movie/20261208 2000 - TRT 1 HD - Kuruluş Osman.ts", Title: "Kuruluş Osman", Description: "Yeni bölüm", Service: "TRT 1 HD", Begin: day.Add(-120*time.Hour + 20*time.Hour).Unix(), Length: "142:05", Size: 9_870_000_000},
		{Filename: "/media/hdd/movie/20261205 2215 - arte HD - Der große Gatsby.ts", Title: "Der große Gatsby", Description: "Spielfilm, USA 2013", Service: "arte HD", Begin: day.Add(-192*time.Hour + 22*time.Hour + 15*time.Minute).Unix(), Length: "137:40", Size: 8_220_000_000},
	}
	for i := range m.movies {
		m.movies[i].Ref = "1:0:0:0:0:0:0:0:0:0:" + m.movies[i].Filename
	}
	return m
}

func (m *Mock) Name() string { return "mock" }

func (m *Mock) serviceName(ref string) string {
	for _, d := range bouquet.DemoServices {
		if bouquet.KeyFromRef(d.Ref()) == bouquet.KeyFromRef(ref) {
			return d.Name
		}
	}
	return "Unbekannt"
}

func (m *Mock) genre(ref string) string {
	for _, d := range bouquet.DemoServices {
		if bouquet.KeyFromRef(d.Ref()) == bouquet.KeyFromRef(ref) {
			return d.Genre
		}
	}
	return "show"
}

func (m *Mock) Status(ctx context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := Status{ServiceRef: m.current, ServiceName: m.serviceName(m.current), Volume: m.volume, Muted: m.muted, Standby: m.standby}
	now := time.Now().Unix()
	for _, t := range m.timers {
		if !t.Disabled && t.Begin <= now && t.End > now && !t.Justplay {
			st.Recording = true
		}
	}
	if evs := m.events(m.current, now, now+1); len(evs) > 0 {
		st.Event = &evs[0]
	}
	return st, nil
}

func (m *Mock) Info(ctx context.Context) (DeviceInfo, error) {
	return DeviceInfo{
		Brand: "Vu+", Model: "Duo 4K SE (Demo)", Chipset: "BCM7444S", Image: "openATV 8.0", Enigma: "2026-12-01",
		Kernel: "4.1.20", Webif: "NextWebif", Uptime: "3d 4h 12m",
		Tuners: []Tuner{
			{Name: "Tuner A", Type: "DVB-S2X FBC"}, {Name: "Tuner B", Type: "DVB-S2X FBC"}, {Name: "Tuner C", Type: "DVB-S2X FBC"},
			{Name: "Tuner D", Type: "DVB-S2X FBC"}, {Name: "Tuner E", Type: "DVB-S2X FBC"}, {Name: "Tuner F", Type: "DVB-S2X FBC"},
			{Name: "Tuner G", Type: "DVB-S2X FBC"}, {Name: "Tuner H", Type: "DVB-S2X FBC"},
		},
		Disks:       []Disk{{Model: "WDC WD20SPZX", Mount: "/media/hdd", Capacity: "1.8 TB", Free: "1.2 TB"}},
		Ifaces:      []Iface{{Name: "eth0", IP: "192.168.1.40", Mac: "00:1D:EC:0A:BC:DE"}},
		Transcoding: true,
	}, nil
}

func (m *Mock) Tuners(ctx context.Context) ([]Tuner, error) {
	info, _ := m.Info(ctx)
	st, _ := m.Status(ctx)
	t := info.Tuners
	if !st.Standby {
		t[0].Live = st.ServiceName
	}
	m.mu.Lock()
	now := time.Now().Unix()
	i := 1
	for _, tm := range m.timers {
		if !tm.Disabled && !tm.Justplay && tm.Begin <= now && tm.End > now && i < len(t) {
			t[i].Rec = tm.ServiceName
			i++
		}
	}
	m.mu.Unlock()
	return t, nil
}

func (m *Mock) Signal(ctx context.Context) (Signal, error) {
	s := int(time.Now().Unix() % 7)
	return Signal{SNR: 86 + s, DB: fmt.Sprintf("%.1f dB", 13.2+float64(s)/10), AGC: 92, BER: 0}, nil
}

func (m *Mock) Bouquets(ctx context.Context, radio bool) ([]Bouquet, error) {
	l, err := m.Store.List()
	if err != nil {
		return nil, err
	}
	key := "tv"
	if radio {
		key = "radio"
	}
	var out []Bouquet
	for _, s := range l[key] {
		out = append(out, Bouquet{Ref: bouquet.IndexRef(s.File, radio), Name: s.Name})
	}
	return out, nil
}

func (m *Mock) Services(ctx context.Context, bouquetRef string) ([]Service, error) {
	file := bouquet.SubBouquetFile(bouquetRef)
	if file == "" {
		return nil, errors.New("unbekanntes Bouquet")
	}
	b, err := m.Store.Get(file)
	if err != nil {
		return nil, err
	}
	var out []Service
	n := 0
	for _, e := range b.Entries {
		switch e.Type {
		case bouquet.TypeMarker:
			out = append(out, Service{Ref: e.Ref, Name: e.Name, Marker: true})
		case bouquet.TypeService, bouquet.TypeStream:
			n++
			out = append(out, Service{Ref: e.Ref, Name: e.Name, Number: n})
		}
	}
	return out, nil
}

func (m *Mock) Zap(ctx context.Context, ref string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.current = ref
	m.standby = false
	return nil
}

func (m *Mock) Key(ctx context.Context, code int, long bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch code {
	case 115:
		m.volume = min(100, m.volume+5)
	case 114:
		m.volume = max(0, m.volume-5)
	case 113:
		m.muted = !m.muted
	case 116:
		m.standby = !m.standby
	}
	return nil
}

func (m *Mock) Volume(ctx context.Context, action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case action == "up":
		m.volume = min(100, m.volume+5)
	case action == "down":
		m.volume = max(0, m.volume-5)
	case action == "mute":
		m.muted = !m.muted
	case strings.HasPrefix(action, "set"):
		var v int
		fmt.Sscanf(action[3:], "%d", &v)
		m.volume = max(0, min(100, v))
	}
	return nil
}

func (m *Mock) Power(ctx context.Context, state int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch state {
	case 0:
		m.standby = !m.standby
	case 4:
		m.standby = false
	case 5:
		m.standby = true
	}
	return nil
}

func (m *Mock) Message(ctx context.Context, text string, kind, timeout int) error { return nil }

// ---- deterministic fake EPG ----

var programs = map[string][][3]string{
	"ard":   {{"Tagesschau", "Nachrichten", "10"}, {"Tatort", "Krimi", "90"}, {"Sportschau", "Sport", "60"}, {"Brisant", "Boulevardmagazin", "45"}, {"Rote Rosen", "Telenovela", "50"}, {"Wer weiß denn sowas?", "Quiz", "50"}, {"Tagesthemen", "Nachrichten", "30"}, {"Polizeiruf 110", "Krimi", "90"}, {"Anne Will", "Talk", "60"}},
	"zdf":   {{"heute", "Nachrichten", "15"}, {"Terra X", "Dokumentation", "45"}, {"Die Rosenheim-Cops", "Krimiserie", "50"}, {"SOKO Wismar", "Krimiserie", "45"}, {"Markus Lanz", "Talk", "75"}, {"Der Bergdoktor", "Arztserie", "45"}, {"heute journal", "Nachrichten", "30"}, {"Aktenzeichen XY", "Magazin", "90"}},
	"doku":  {{"Xenius", "Wissensmagazin", "30"}, {"Wilde Inseln", "Naturdoku", "50"}, {"Mythen der Antike", "Geschichte", "55"}, {"Re:", "Reportage", "30"}, {"Der Spielfilm am Abend", "Spielfilm", "110"}, {"Abenteuer Erde", "Natur", "45"}},
	"serie": {{"The Mallorca Files", "Krimiserie", "45"}, {"Doctor Who", "Science-Fiction", "50"}, {"Blind ermittelt", "Krimi", "90"}, {"Fargo", "Thriller-Serie", "55"}},
	"news":  {{"Nachrichten", "Aktuell", "30"}, {"Börse am Abend", "Wirtschaft", "15"}, {"Reportage", "Hintergrund", "45"}, {"Der Tag", "Magazin", "30"}, {"Interview", "Gespräch", "30"}},
	"kids":  {{"Die Sendung mit der Maus", "Kinder", "30"}, {"Logo!", "Kindernachrichten", "10"}, {"Sesamstraße", "Kinder", "25"}, {"Wissen macht Ah!", "Kinder", "25"}},
	"regio": {{"Lokalzeit", "Regionalmagazin", "30"}, {"Die Story", "Reportage", "45"}, {"Quarks", "Wissen", "45"}, {"Rundschau", "Nachrichten", "15"}},
	"show":  {{"Wer wird Millionär?", "Quiz", "90"}, {"Explosiv", "Magazin", "30"}, {"Die Höhle der Löwen", "Show", "120"}, {"Shopping Queen", "Doku-Soap", "60"}, {"Nachrichten", "News", "15"}, {"Alarm für Cobra 11", "Actionserie", "60"}},
	"film":  {{"Spielfilm: Inception", "Science-Fiction", "150"}, {"The Big Bang Theory", "Sitcom", "25"}, {"Galileo", "Wissensmagazin", "60"}, {"Spielfilm: Dune", "Science-Fiction", "155"}, {"Die Simpsons", "Zeichentrick", "25"}},
	"sport": {{"Fußball live", "Sport", "120"}, {"Darts WM", "Sport", "180"}, {"Doppelpass", "Talk", "120"}, {"Ski Alpin", "Wintersport", "90"}},
	"dizi":  {{"Haberler", "Haber", "60"}, {"Kuruluş Osman", "Dizi", "150"}, {"Yabancı Damat", "Dizi", "90"}, {"Kim Milyoner Olmak İster?", "Yarışma", "120"}, {"Gönül Dağı", "Dizi", "120"}},
	"radio": {{"Musik am Morgen", "Musik", "180"}, {"Nachrichten", "News", "5"}, {"Hits der 90er", "Musik", "120"}, {"Die Nacht", "Musik", "240"}},
}

func hashOf(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))
	return h.Sum32()
}

func (m *Mock) events(ref string, from, to int64) []Event {
	if bouquet.KeyFromRef(ref) == "" || IsMarker(ref) {
		return nil
	}
	pool := programs[m.genre(ref)]
	name := m.serviceName(ref)
	h := hashOf(ref)
	// start 3 days back at 05:00 local time
	start := time.Unix(from, 0).Add(-72 * time.Hour)
	t := time.Date(start.Year(), start.Month(), start.Day(), 5, 0, 0, 0, start.Location()).Unix()
	idx := int(h % uint32(len(pool)))
	var out []Event
	for t < to {
		p := pool[idx%len(pool)]
		var dur int64
		fmt.Sscanf(p[2], "%d", &dur)
		dur *= 60
		// add some variety
		dur += int64((h>>uint(idx%13))%3) * 5 * 60
		if t+dur > from {
			out = append(out, Event{
				ID: int((h + uint32(t/60)) % 65000), ServiceRef: ref, ServiceName: name, Title: p[0], Short: p[1],
				Long:  fmt.Sprintf("%s – %s. Eine Sendung auf %s. (Demo-EPG von NextWebif)", p[0], p[1], name),
				Begin: t, Duration: dur,
			})
		}
		t += dur
		idx += 1 + int(h%2)
	}
	return out
}

func (m *Mock) bouquetEvents(ctx context.Context, b string, f func(ref string) []Event) ([]Event, error) {
	svcs, err := m.Services(ctx, b)
	if err != nil {
		return nil, err
	}
	var out []Event
	for _, s := range svcs {
		if !s.Marker {
			out = append(out, f(s.Ref)...)
		}
	}
	return out, nil
}

func (m *Mock) EPGNow(ctx context.Context, b string) ([]Event, error) {
	now := time.Now().Unix()
	return m.bouquetEvents(ctx, b, func(r string) []Event {
		e := m.events(r, now, now+1)
		if len(e) > 1 {
			e = e[:1]
		}
		return e
	})
}

func (m *Mock) EPGNext(ctx context.Context, b string) ([]Event, error) {
	now := time.Now().Unix()
	return m.bouquetEvents(ctx, b, func(r string) []Event {
		e := m.events(r, now, now+6*3600)
		if len(e) > 1 {
			return e[1:2]
		}
		return nil
	})
}

func (m *Mock) EPGService(ctx context.Context, ref string) ([]Event, error) {
	now := time.Now().Unix()
	return m.events(ref, now, now+7*86400), nil
}

func (m *Mock) EPGMulti(ctx context.Context, b string, from, to int64) ([]Event, error) {
	return m.bouquetEvents(ctx, b, func(r string) []Event { return m.events(r, from, to) })
}

func (m *Mock) EPGSearch(ctx context.Context, q string) ([]Event, error) {
	q = strings.ToLower(q)
	now := time.Now().Unix()
	var out []Event
	for _, d := range bouquet.DemoServices {
		for _, e := range m.events(d.Ref(), now, now+3*86400) {
			if strings.Contains(strings.ToLower(e.Title+" "+e.Short), q) {
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Begin < out[j].Begin })
	if len(out) > 200 {
		out = out[:200]
	}
	return out, nil
}

func (m *Mock) Timers(ctx context.Context) ([]Timer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().Unix()
	out := make([]Timer, len(m.timers))
	for i, t := range m.timers {
		switch {
		case t.End < now:
			t.State = 3
		case t.Begin <= now:
			t.State = 2
		default:
			t.State = 0
		}
		out[i] = t
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Begin < out[j].Begin })
	return out, nil
}

func (m *Mock) TimerAdd(ctx context.Context, r TimerRequest) error {
	if r.EventID > 0 && r.Begin == 0 {
		now := time.Now().Unix()
		for _, e := range m.events(r.ServiceRef, now-86400, now+7*86400) {
			if e.ID == r.EventID {
				r.Begin, r.End, r.Name, r.Description = e.Begin-180, e.Begin+e.Duration+600, e.Title, e.Short
				break
			}
		}
		if r.Begin == 0 {
			return errors.New("Sendung nicht gefunden")
		}
	}
	if r.End <= r.Begin {
		return errors.New("Ende muss nach dem Beginn liegen")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.timers {
		if t.ServiceRef == r.ServiceRef && t.Begin < r.End && r.Begin < t.End {
			return errors.New("Konflikt: Für diesen Sender existiert bereits ein Timer in diesem Zeitraum")
		}
	}
	m.timers = append(m.timers, Timer{ServiceRef: r.ServiceRef, ServiceName: m.serviceName(r.ServiceRef), Name: r.Name,
		Description: r.Description, Begin: r.Begin, End: r.End, EventID: r.EventID, Justplay: r.Justplay, Repeated: r.Repeated})
	return nil
}

func (m *Mock) TimerDelete(ctx context.Context, ref string, begin, end int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.timers {
		if t.ServiceRef == ref && t.Begin == begin && t.End == end {
			m.timers = append(m.timers[:i], m.timers[i+1:]...)
			return nil
		}
	}
	return errors.New("Timer nicht gefunden")
}

func (m *Mock) TimerToggle(ctx context.Context, ref string, begin, end int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, t := range m.timers {
		if t.ServiceRef == ref && t.Begin == begin && t.End == end {
			m.timers[i].Disabled = !t.Disabled
			return nil
		}
	}
	return errors.New("Timer nicht gefunden")
}

func (m *Mock) Movies(ctx context.Context, dir string) (MovieList, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return MovieList{Directory: "/media/hdd/movie/", Folders: []string{"Serien", "Filme"}, Movies: append([]Movie(nil), m.movies...)}, nil
}

func (m *Mock) MovieDelete(ctx context.Context, ref string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, mv := range m.movies {
		if mv.Ref == ref {
			m.movies = append(m.movies[:i], m.movies[i+1:]...)
			return nil
		}
	}
	return errors.New("Aufnahme nicht gefunden")
}

func (m *Mock) Settings(ctx context.Context) ([]Setting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Setting, 0, len(m.config))
	for k, v := range m.config {
		out = append(out, Setting{Key: k, Value: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (m *Mock) SetSetting(ctx context.Context, key, value string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.config[key]; !ok {
		return errors.New("unbekannte Einstellung")
	}
	m.config[key] = value
	return nil
}

func (m *Mock) ReloadServices(ctx context.Context, mode int) error { return nil }

func (m *Mock) Screenshot(ctx context.Context, mode string, width int) (io.ReadCloser, string, error) {
	m.mu.Lock()
	h := hashOf(m.current)
	m.mu.Unlock()
	w, ht := 640, 360
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	c1 := color.RGBA{uint8(h), uint8(h >> 8), uint8(h >> 16), 255}
	for y := 0; y < ht; y++ {
		for x := 0; x < w; x++ {
			f := float64(x+y) / float64(w+ht)
			img.Set(x, y, color.RGBA{uint8(float64(c1.R) * (1 - f) / 1.5), uint8(float64(c1.G)*f/1.5 + 20), uint8(120 + 80*f), 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	return io.NopCloser(&buf), "image/jpeg", nil
}

func (m *Mock) StreamURL(ref string, port int) string { return "" }
func (m *Mock) FileURL(path string) string            { return "" }
func (m *Mock) Picon(ctx context.Context, name string) (io.ReadCloser, string, error) {
	return nil, "", errors.New("keine Picons im Demo-Modus")
}
