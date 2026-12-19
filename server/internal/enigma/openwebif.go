package enigma

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OpenWebif talks to the OpenWebif JSON API (shipped with every OpenATV image).
// On the box itself this is http://127.0.0.1.
type OpenWebif struct {
	mu       sync.RWMutex
	Base     *url.URL
	User     string
	Password string
	client   *http.Client
}

func NewOpenWebif(base, user, password string) (*OpenWebif, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return nil, err
	}
	return &OpenWebif{Base: u, User: user, Password: password, client: &http.Client{Timeout: 20 * time.Second}}, nil
}

func (o *OpenWebif) Name() string { return "openwebif" }

func (o *OpenWebif) base() url.URL {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return *o.Base
}

// SetBase points the adapter to another address, e.g. when OpenWebif was
// moved to another port so that NextWebif can take over port 80.
func (o *OpenWebif) SetBase(base string) error {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return err
	}
	o.mu.Lock()
	o.Base = u
	o.mu.Unlock()
	return nil
}

func (o *OpenWebif) req(ctx context.Context, method, path string, q url.Values) (*http.Response, error) {
	u := o.base()
	u.Path = strings.TrimRight(u.Path, "/") + path
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(q.Encode())
	} else if q != nil {
		u.RawQuery = q.Encode()
	}
	r, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if o.User != "" {
		r.SetBasicAuth(o.User, o.Password)
	}
	resp, err := o.client.Do(r)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("openwebif %s: HTTP %d", path, resp.StatusCode)
	}
	return resp, nil
}

func (o *OpenWebif) getJSON(ctx context.Context, path string, q url.Values) (map[string]any, error) {
	return o.doJSON(ctx, http.MethodGet, path, q)
}

func (o *OpenWebif) doJSON(ctx context.Context, method, path string, q url.Values) (map[string]any, error) {
	resp, err := o.req(ctx, method, path, q)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("openwebif %s: %w", path, err)
	}
	if r, ok := m["result"]; ok && !toBool(r) {
		if msg := toString(m["message"]); msg != "" {
			return m, fmt.Errorf("%s", msg)
		}
	}
	return m, nil
}

func (o *OpenWebif) simple(ctx context.Context, path string, q url.Values) error {
	_, err := o.getJSON(ctx, path, q)
	return err
}

// ---- loose JSON helpers (OpenWebif mixes strings, numbers and bools) ----

func toString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprint(t)
	}
}

func toInt(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case string:
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(t), "%"))
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return int64(f)
		}
	case bool:
		if t {
			return 1
		}
	}
	return 0
}

func toBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "yes" || s == "on"
	case float64:
		return t != 0
	}
	return false
}

func list(m map[string]any, key string) []map[string]any {
	arr, _ := m[key].([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, a := range arr {
		if mm, ok := a.(map[string]any); ok {
			out = append(out, mm)
		}
	}
	return out
}

// ---- Adapter implementation ----

func (o *OpenWebif) Status(ctx context.Context) (Status, error) {
	m, err := o.getJSON(ctx, "/api/statusinfo", nil)
	if err != nil {
		return Status{}, err
	}
	st := Status{
		ServiceRef:  toString(m["currservice_serviceref"]),
		ServiceName: toString(m["currservice_station"]),
		Volume:      int(toInt(m["volume"])),
		Muted:       toBool(m["muted"]),
		Standby:     toBool(m["inStandby"]),
		Recording:   toBool(m["isRecording"]),
	}
	if title := toString(m["currservice_name"]); title != "" && title != "N/A" {
		begin := toInt(m["currservice_begin_timestamp"])
		end := toInt(m["currservice_end_timestamp"])
		st.Event = &Event{
			ServiceRef: st.ServiceRef, ServiceName: st.ServiceName, Title: title,
			Short: toString(m["currservice_description"]), Long: toString(m["currservice_fulldescription"]),
			Begin: begin, Duration: end - begin,
		}
	}
	return st, nil
}

func (o *OpenWebif) Info(ctx context.Context) (DeviceInfo, error) {
	m, err := o.getJSON(ctx, "/api/about", nil)
	if err != nil {
		return DeviceInfo{}, err
	}
	info, _ := m["info"].(map[string]any)
	if info == nil {
		info = m
	}
	d := DeviceInfo{
		Brand: toString(info["brand"]), Model: toString(info["model"]), Chipset: toString(info["chipset"]),
		Image:  strings.TrimSpace(toString(info["friendlyimagedistro"]) + " " + toString(info["imagever"])),
		Enigma: toString(info["enigmaver"]), Kernel: toString(info["kernelver"]),
		Webif: toString(info["webifver"]), Uptime: toString(info["uptime"]),
		Transcoding: toBool(info["transcoding"]),
	}
	d.Tuners = parseTuners(info)
	for _, h := range list(info, "hdd") {
		d.Disks = append(d.Disks, Disk{Model: toString(h["model"]), Mount: toString(h["mount"]),
			Capacity: toString(h["capacity"]), Free: toString(h["free"])})
	}
	for _, i := range list(info, "ifaces") {
		d.Ifaces = append(d.Ifaces, Iface{Name: toString(i["name"]), IP: toString(i["ip"]), Mac: toString(i["mac"])})
	}
	return d, nil
}

// usage fields of /api/about can be a string or a list of strings
func usage(v any) string {
	switch t := v.(type) {
	case []any:
		var parts []string
		for _, x := range t {
			if s := strings.TrimSpace(toString(x)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	default:
		s := strings.TrimSpace(toString(v))
		if s == "N/A" {
			return ""
		}
		return s
	}
}

func parseTuners(info map[string]any) []Tuner {
	var out []Tuner
	for _, t := range list(info, "tuners") {
		out = append(out, Tuner{Name: toString(t["name"]), Type: toString(t["type"]),
			Live: usage(t["live"]), Rec: usage(t["rec"]), Stream: usage(t["stream"])})
	}
	return out
}

func (o *OpenWebif) Tuners(ctx context.Context) ([]Tuner, error) {
	m, err := o.getJSON(ctx, "/api/about", nil)
	if err != nil {
		return nil, err
	}
	info, _ := m["info"].(map[string]any)
	if info == nil {
		info = m
	}
	return parseTuners(info), nil
}

func (o *OpenWebif) Signal(ctx context.Context) (Signal, error) {
	m, err := o.getJSON(ctx, "/api/signal", nil)
	if err != nil {
		return Signal{}, err
	}
	return Signal{SNR: int(toInt(m["snr"])), DB: toString(m["db"]), AGC: int(toInt(m["agc"])), BER: int(toInt(m["ber"]))}, nil
}

func BouquetRoot(radio bool) string {
	if radio {
		return `1:7:2:0:0:0:0:0:0:0:FROM BOUQUET "bouquets.radio" ORDER BY bouquet`
	}
	return `1:7:1:0:0:0:0:0:0:0:FROM BOUQUET "bouquets.tv" ORDER BY bouquet`
}

func (o *OpenWebif) Bouquets(ctx context.Context, radio bool) ([]Bouquet, error) {
	m, err := o.getJSON(ctx, "/api/getservices", url.Values{"sRef": {BouquetRoot(radio)}})
	if err != nil {
		return nil, err
	}
	var out []Bouquet
	for _, s := range list(m, "services") {
		out = append(out, Bouquet{Ref: toString(s["servicereference"]), Name: toString(s["servicename"])})
	}
	return out, nil
}

func IsMarker(ref string) bool {
	p := strings.SplitN(ref, ":", 3)
	return len(p) >= 2 && (p[1] == "64" || p[1] == "320")
}

func (o *OpenWebif) Services(ctx context.Context, bouquetRef string) ([]Service, error) {
	m, err := o.getJSON(ctx, "/api/getservices", url.Values{"sRef": {bouquetRef}})
	if err != nil {
		return nil, err
	}
	var out []Service
	for _, s := range list(m, "services") {
		ref := toString(s["servicereference"])
		out = append(out, Service{Ref: ref, Name: toString(s["servicename"]), Number: int(toInt(s["pos"])), Marker: IsMarker(ref)})
	}
	return out, nil
}

func (o *OpenWebif) Zap(ctx context.Context, ref string) error {
	return o.simple(ctx, "/api/zap", url.Values{"sRef": {ref}})
}

func (o *OpenWebif) Key(ctx context.Context, code int, long bool) error {
	q := url.Values{"command": {strconv.Itoa(code)}}
	if long {
		q.Set("type", "long")
	}
	return o.simple(ctx, "/api/remotecontrol", q)
}

func (o *OpenWebif) Volume(ctx context.Context, action string) error {
	return o.simple(ctx, "/api/vol", url.Values{"set": {action}})
}

func (o *OpenWebif) Power(ctx context.Context, state int) error {
	return o.simple(ctx, "/api/powerstate", url.Values{"newstate": {strconv.Itoa(state)}})
}

func (o *OpenWebif) Message(ctx context.Context, text string, kind, timeout int) error {
	return o.simple(ctx, "/api/message", url.Values{"text": {text}, "type": {strconv.Itoa(kind)}, "timeout": {strconv.Itoa(timeout)}})
}

func parseEvents(m map[string]any) []Event {
	var out []Event
	for _, e := range list(m, "events") {
		begin := toInt(e["begin_timestamp"])
		if begin == 0 {
			continue
		}
		out = append(out, Event{
			ID: int(toInt(e["id"])), ServiceRef: toString(e["sref"]), ServiceName: toString(e["sname"]),
			Title: toString(e["title"]), Short: toString(e["shortdesc"]), Long: toString(e["longdesc"]),
			Begin: begin, Duration: toInt(e["duration_sec"]),
		})
	}
	return out
}

func (o *OpenWebif) epg(ctx context.Context, path string, q url.Values) ([]Event, error) {
	m, err := o.getJSON(ctx, path, q)
	if err != nil {
		return nil, err
	}
	return parseEvents(m), nil
}

func (o *OpenWebif) EPGNow(ctx context.Context, b string) ([]Event, error) {
	return o.epg(ctx, "/api/epgnow", url.Values{"bRef": {b}})
}
func (o *OpenWebif) EPGNext(ctx context.Context, b string) ([]Event, error) {
	return o.epg(ctx, "/api/epgnext", url.Values{"bRef": {b}})
}
func (o *OpenWebif) EPGService(ctx context.Context, ref string) ([]Event, error) {
	return o.epg(ctx, "/api/epgservice", url.Values{"sRef": {ref}})
}
func (o *OpenWebif) EPGMulti(ctx context.Context, b string, from, to int64) ([]Event, error) {
	return o.epg(ctx, "/api/epgmulti", url.Values{"bRef": {b}, "time": {strconv.FormatInt(from, 10)}, "endTime": {strconv.FormatInt((to-from)/60, 10)}})
}
func (o *OpenWebif) EPGSearch(ctx context.Context, query string) ([]Event, error) {
	return o.epg(ctx, "/api/epgsearch", url.Values{"search": {query}})
}

func (o *OpenWebif) Timers(ctx context.Context) ([]Timer, error) {
	m, err := o.getJSON(ctx, "/api/timerlist", nil)
	if err != nil {
		return nil, err
	}
	var out []Timer
	for _, t := range list(m, "timers") {
		out = append(out, Timer{
			ServiceRef: toString(t["serviceref"]), ServiceName: toString(t["servicename"]),
			Name: toString(t["name"]), Description: toString(t["description"]),
			Begin: toInt(t["begin"]), End: toInt(t["end"]), State: int(toInt(t["state"])),
			Disabled: toBool(t["disabled"]), Repeated: int(toInt(t["repeated"])), EventID: int(toInt(t["eit"])),
			Justplay: toBool(t["justplay"]),
		})
	}
	return out, nil
}

func (o *OpenWebif) TimerAdd(ctx context.Context, t TimerRequest) error {
	if t.EventID > 0 && t.Begin == 0 {
		return o.simple(ctx, "/api/timeraddbyeventid", url.Values{"sRef": {t.ServiceRef}, "eventid": {strconv.Itoa(t.EventID)}})
	}
	q := url.Values{
		"sRef": {t.ServiceRef}, "begin": {strconv.FormatInt(t.Begin, 10)}, "end": {strconv.FormatInt(t.End, 10)},
		"name": {t.Name}, "description": {t.Description}, "repeated": {strconv.Itoa(t.Repeated)},
	}
	if t.Justplay {
		q.Set("justplay", "1")
	}
	return o.simple(ctx, "/api/timeradd", q)
}

func timerKey(ref string, begin, end int64) url.Values {
	return url.Values{"sRef": {ref}, "begin": {strconv.FormatInt(begin, 10)}, "end": {strconv.FormatInt(end, 10)}}
}

func (o *OpenWebif) TimerDelete(ctx context.Context, ref string, begin, end int64) error {
	return o.simple(ctx, "/api/timerdelete", timerKey(ref, begin, end))
}
func (o *OpenWebif) TimerToggle(ctx context.Context, ref string, begin, end int64) error {
	return o.simple(ctx, "/api/timertogglestatus", timerKey(ref, begin, end))
}

func (o *OpenWebif) Movies(ctx context.Context, dir string) (MovieList, error) {
	q := url.Values{}
	if dir != "" {
		q.Set("dirname", dir)
	}
	m, err := o.getJSON(ctx, "/api/movielist", q)
	if err != nil {
		return MovieList{}, err
	}
	ml := MovieList{Directory: toString(m["directory"])}
	if b, ok := m["bookmarks"].([]any); ok {
		for _, x := range b {
			ml.Folders = append(ml.Folders, toString(x))
		}
	}
	for _, mv := range list(m, "movies") {
		ml.Movies = append(ml.Movies, Movie{
			Ref: toString(mv["serviceref"]), Filename: toString(mv["filename"]), Title: toString(mv["eventname"]),
			Description: toString(mv["description"]), Service: toString(mv["servicename"]),
			Begin: toInt(mv["recordingtime"]), Length: toString(mv["length"]), Size: toInt(mv["filesize"]),
		})
	}
	return ml, nil
}

func (o *OpenWebif) MovieDelete(ctx context.Context, ref string) error {
	return o.simple(ctx, "/api/moviedelete", url.Values{"sRef": {ref}})
}

func (o *OpenWebif) Settings(ctx context.Context) ([]Setting, error) {
	m, err := o.getJSON(ctx, "/api/settings", nil)
	if err != nil {
		return nil, err
	}
	arr, _ := m["settings"].([]any)
	out := make([]Setting, 0, len(arr))
	for _, a := range arr {
		if pair, ok := a.([]any); ok && len(pair) == 2 {
			out = append(out, Setting{Key: toString(pair[0]), Value: toString(pair[1])})
		}
	}
	return out, nil
}

func (o *OpenWebif) SetSetting(ctx context.Context, key, value string) error {
	_, err := o.doJSON(ctx, http.MethodPost, "/api/saveconfig", url.Values{"key": {key}, "value": {value}})
	return err
}

func (o *OpenWebif) ReloadServices(ctx context.Context, mode int) error {
	return o.simple(ctx, "/api/servicelistreload", url.Values{"mode": {strconv.Itoa(mode)}})
}

func (o *OpenWebif) Screenshot(ctx context.Context, mode string, width int) (io.ReadCloser, string, error) {
	if mode == "" {
		mode = "all"
	}
	q := url.Values{"format": {"jpg"}, "mode": {mode}, "r": {strconv.Itoa(width)}, "t": {strconv.FormatInt(time.Now().UnixNano(), 10)}}
	resp, err := o.req(ctx, http.MethodGet, "/grab", q)
	if err != nil {
		return nil, "", err
	}
	return resp.Body, resp.Header.Get("Content-Type"), nil
}

func (o *OpenWebif) StreamURL(ref string, port int) string {
	b := o.base()
	host := b.Hostname()
	if port == 0 {
		port = 8001
	}
	return fmt.Sprintf("http://%s:%d/%s", host, port, ref)
}

func (o *OpenWebif) FileURL(path string) string {
	u := o.base()
	u.Path = "/file"
	u.RawQuery = url.Values{"file": {path}}.Encode()
	return u.String()
}

func (o *OpenWebif) Picon(ctx context.Context, name string) (io.ReadCloser, string, error) {
	resp, err := o.req(ctx, http.MethodGet, "/picon/"+url.PathEscape(name), nil)
	if err != nil {
		return nil, "", err
	}
	return resp.Body, resp.Header.Get("Content-Type"), nil
}
