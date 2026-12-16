package enigma

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// DefaultBridgeSocket is where the NextWebif enigma2 plugin listens.
const DefaultBridgeSocket = "/var/run/nextwebif-bridge.sock"

// ErrBridgeInternal marks a failure inside the bridge (bug or missing enigma2
// API) as opposed to an error meant for the user. The Auto adapter falls back
// to OpenWebif on these.
var ErrBridgeInternal = errors.New("bridge internal error")

// Bridge talks to the NextWebif plugin running inside enigma2 – no OpenWebif
// needed.
type Bridge struct {
	Socket string
	client *http.Client
}

func NewBridge(socket string) *Bridge {
	if socket == "" {
		socket = DefaultBridgeSocket
	}
	return &Bridge{Socket: socket, client: &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		}},
	}}
}

func (b *Bridge) Name() string { return "bridge" }

type bridgeResp struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    string          `json:"error"`
	Internal bool            `json:"internal"`
}

type transportError struct{ err error }

func (e transportError) Error() string { return "bridge: " + e.err.Error() }
func (e transportError) Unwrap() error { return ErrBridgeInternal }

func (b *Bridge) call(ctx context.Context, method, path string, q url.Values, body any, out any) error {
	u := "http://bridge" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		if isTimeout(err) {
			// the bridge is listening but enigma2's main thread is busy (EPG
			// import, standby tasks …) – OpenWebif lives in the same thread,
			// so falling back would not help
			return ErrBusy
		}
		return transportError{err}
	}
	defer resp.Body.Close()
	var r bridgeResp
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return transportError{fmt.Errorf("%s: %w", path, err)}
	}
	if !r.OK {
		if r.Internal || resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %s %s", ErrBridgeInternal, path, r.Error)
		}
		return errors.New(r.Error)
	}
	if out != nil && len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, out); err != nil {
			return fmt.Errorf("%w: %s: %v", ErrBridgeInternal, path, err)
		}
	}
	return nil
}

func (b *Bridge) get(ctx context.Context, path string, q url.Values, out any) error {
	return b.call(ctx, http.MethodGet, path, q, nil, out)
}

func (b *Bridge) post(ctx context.Context, path string, body any) error {
	return b.call(ctx, http.MethodPost, path, nil, body, nil)
}

// Ping checks that the plugin is up.
// ErrBusy: enigma2 did not answer in time.
var ErrBusy = errors.New("enigma2 ist gerade beschäftigt und antwortet nicht")

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (b *Bridge) Ping(ctx context.Context) error {
	if _, err := os.Stat(b.Socket); err != nil {
		return transportError{err}
	}
	err := b.get(ctx, "/ping", nil, nil)
	if errors.Is(err, ErrBusy) {
		return nil // listening, just busy
	}
	return err
}

func (b *Bridge) Status(ctx context.Context) (s Status, err error) {
	err = b.get(ctx, "/status", nil, &s)
	return
}
func (b *Bridge) Info(ctx context.Context) (d DeviceInfo, err error) {
	err = b.get(ctx, "/info", nil, &d)
	return
}
func (b *Bridge) Tuners(ctx context.Context) (t []Tuner, err error) {
	err = b.get(ctx, "/tuners", nil, &t)
	return
}
func (b *Bridge) Signal(ctx context.Context) (s Signal, err error) {
	err = b.get(ctx, "/signal", nil, &s)
	return
}
func (b *Bridge) Bouquets(ctx context.Context, radio bool) (out []Bouquet, err error) {
	q := url.Values{}
	if radio {
		q.Set("radio", "1")
	}
	err = b.get(ctx, "/bouquets", q, &out)
	return
}
func (b *Bridge) Services(ctx context.Context, ref string) (out []Service, err error) {
	err = b.get(ctx, "/services", url.Values{"ref": {ref}}, &out)
	return
}
func (b *Bridge) Zap(ctx context.Context, ref string) error {
	return b.post(ctx, "/zap", map[string]any{"ref": ref})
}
func (b *Bridge) Key(ctx context.Context, code int, long bool) error {
	return b.post(ctx, "/key", map[string]any{"code": code, "long": long})
}
func (b *Bridge) Volume(ctx context.Context, action string) error {
	return b.post(ctx, "/volume", map[string]any{"action": action})
}
func (b *Bridge) Power(ctx context.Context, state int) error {
	return b.post(ctx, "/power", map[string]any{"state": state})
}
func (b *Bridge) Message(ctx context.Context, text string, kind, timeout int) error {
	return b.post(ctx, "/message", map[string]any{"text": text, "type": kind, "timeout": timeout})
}

func (b *Bridge) epg(ctx context.Context, path string, q url.Values) (out []Event, err error) {
	err = b.get(ctx, path, q, &out)
	return
}
func (b *Bridge) EPGNow(ctx context.Context, bref string) ([]Event, error) {
	return b.epg(ctx, "/epg/now", url.Values{"bref": {bref}})
}
func (b *Bridge) EPGNext(ctx context.Context, bref string) ([]Event, error) {
	return b.epg(ctx, "/epg/next", url.Values{"bref": {bref}})
}
func (b *Bridge) EPGService(ctx context.Context, ref string) ([]Event, error) {
	return b.epg(ctx, "/epg/service", url.Values{"ref": {ref}})
}
func (b *Bridge) EPGMulti(ctx context.Context, bref string, from, to int64) ([]Event, error) {
	return b.epg(ctx, "/epg/multi", url.Values{"bref": {bref}, "from": {strconv.FormatInt(from, 10)}, "to": {strconv.FormatInt(to, 10)}})
}
func (b *Bridge) EPGSearch(ctx context.Context, query string) ([]Event, error) {
	return b.epg(ctx, "/epg/search", url.Values{"q": {query}})
}

func (b *Bridge) Timers(ctx context.Context) (out []Timer, err error) {
	err = b.get(ctx, "/timers", nil, &out)
	return
}
func (b *Bridge) TimerAdd(ctx context.Context, t TimerRequest) error {
	return b.post(ctx, "/timers", t)
}
func (b *Bridge) TimerDelete(ctx context.Context, ref string, begin, end int64) error {
	return b.post(ctx, "/timers/delete", map[string]any{"ref": ref, "begin": begin, "end": end})
}
func (b *Bridge) TimerToggle(ctx context.Context, ref string, begin, end int64) error {
	return b.post(ctx, "/timers/toggle", map[string]any{"ref": ref, "begin": begin, "end": end})
}

func (b *Bridge) Movies(ctx context.Context, dir string) (ml MovieList, err error) {
	q := url.Values{}
	if dir != "" {
		q.Set("dir", dir)
	}
	err = b.get(ctx, "/movies", q, &ml)
	return
}
func (b *Bridge) MovieDelete(ctx context.Context, ref string) error {
	return b.post(ctx, "/movies/delete", map[string]any{"ref": ref})
}

func (b *Bridge) Settings(ctx context.Context) (out []Setting, err error) {
	err = b.get(ctx, "/settings", nil, &out)
	return
}
func (b *Bridge) SetSetting(ctx context.Context, key, value string) error {
	return b.post(ctx, "/settings", map[string]any{"key": key, "value": value})
}
func (b *Bridge) ReloadServices(ctx context.Context, mode int) error {
	return b.post(ctx, "/reload", map[string]any{"mode": mode})
}

// Screenshot uses the box's own grab tool – the bridge runs on the box.
func (b *Bridge) Screenshot(ctx context.Context, mode string, width int) (io.ReadCloser, string, error) {
	bin, err := exec.LookPath("grab")
	if err != nil {
		return nil, "", fmt.Errorf("%w: grab not found", ErrBridgeInternal)
	}
	args := []string{"-j", "80"}
	switch mode {
	case "osd":
		args = append(args, "-o")
	case "video":
		args = append(args, "-v")
	}
	if width > 0 {
		args = append(args, "-r", strconv.Itoa(width))
	}
	f, err := os.CreateTemp("", "nw-grab-*.jpg")
	if err != nil {
		return nil, "", err
	}
	name := f.Name()
	f.Close()
	c, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(c, bin, append(args, name)...).CombinedOutput(); err != nil {
		os.Remove(name)
		return nil, "", fmt.Errorf("%w: grab: %v %s", ErrBridgeInternal, err, out)
	}
	data, err := os.ReadFile(name)
	os.Remove(name)
	if err != nil {
		return nil, "", err
	}
	return io.NopCloser(bytes.NewReader(data)), "image/jpeg", nil
}

// enigma2's own stream server – no OpenWebif involved.
func (b *Bridge) StreamURL(ref string, port int) string {
	if port == 0 {
		port = 8001
	}
	return fmt.Sprintf("http://127.0.0.1:%d/%s", port, ref)
}
func (b *Bridge) FileURL(path string) string { return "" }
func (b *Bridge) Picon(ctx context.Context, name string) (io.ReadCloser, string, error) {
	return nil, "", errors.New("picons are read from disk")
}
