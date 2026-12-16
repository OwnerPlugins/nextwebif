package enigma

import (
	"context"
	"errors"
	"io"
	"log"
	"sync"
	"time"
)

// Auto prefers the native bridge and falls back to OpenWebif whenever the
// bridge is not running (plugin not loaded yet, enigma2 restarting) or a
// bridge call fails internally (an enigma2 API the bridge does not handle on
// this image). Errors meant for the user (timer conflict …) are passed on.
type Auto struct {
	Bridge   *Bridge
	Fallback Adapter

	mu       sync.Mutex
	up       bool
	checked  time.Time
	lastLogs map[string]time.Time
}

func NewAuto(b *Bridge, fallback Adapter) *Auto {
	return &Auto{Bridge: b, Fallback: fallback, lastLogs: map[string]time.Time{}}
}

func (a *Auto) bridgeUp(ctx context.Context) bool {
	a.mu.Lock()
	if time.Since(a.checked) < 15*time.Second {
		up := a.up
		a.mu.Unlock()
		return up
	}
	a.mu.Unlock()
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	err := a.Bridge.Ping(c)
	cancel()
	a.mu.Lock()
	defer a.mu.Unlock()
	if (err == nil) != a.up {
		if err == nil {
			log.Printf("enigma2-Bridge verbunden")
		} else {
			log.Printf("enigma2-Bridge nicht erreichbar, nutze OpenWebif (%v)", err)
		}
	}
	a.up, a.checked = err == nil, time.Now()
	return a.up
}

func (a *Auto) markDown() {
	a.mu.Lock()
	a.up, a.checked = false, time.Now()
	a.mu.Unlock()
}

func (a *Auto) logOnce(what string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.lastLogs[what]) > 10*time.Minute {
		a.lastLogs[what] = time.Now()
		log.Printf("Bridge-Fehler bei %s, nutze OpenWebif: %v", what, err)
	}
}

// Name tells the UI which backend is answering.
func (a *Auto) Name() string {
	if a.bridgeUp(context.Background()) {
		return "bridge"
	}
	return "openwebif"
}

func run[T any](a *Auto, ctx context.Context, what string, f func(Adapter) (T, error)) (T, error) {
	if a.bridgeUp(ctx) {
		v, err := f(a.Bridge)
		if err == nil || !errors.Is(err, ErrBridgeInternal) || a.Fallback == nil {
			return v, err
		}
		var te transportError
		if errors.As(err, &te) {
			a.markDown()
		}
		a.logOnce(what, err)
	}
	if a.Fallback == nil {
		var zero T
		return zero, errors.New("enigma2-Bridge nicht erreichbar")
	}
	return f(a.Fallback)
}

func run0(a *Auto, ctx context.Context, what string, f func(Adapter) error) error {
	_, err := run(a, ctx, what, func(x Adapter) (struct{}, error) { return struct{}{}, f(x) })
	return err
}

func (a *Auto) Status(ctx context.Context) (Status, error) {
	return run(a, ctx, "status", func(x Adapter) (Status, error) { return x.Status(ctx) })
}
func (a *Auto) Info(ctx context.Context) (DeviceInfo, error) {
	return run(a, ctx, "info", func(x Adapter) (DeviceInfo, error) { return x.Info(ctx) })
}
func (a *Auto) Tuners(ctx context.Context) ([]Tuner, error) {
	return run(a, ctx, "tuners", func(x Adapter) ([]Tuner, error) { return x.Tuners(ctx) })
}
func (a *Auto) Signal(ctx context.Context) (Signal, error) {
	return run(a, ctx, "signal", func(x Adapter) (Signal, error) { return x.Signal(ctx) })
}
func (a *Auto) Bouquets(ctx context.Context, radio bool) ([]Bouquet, error) {
	return run(a, ctx, "bouquets", func(x Adapter) ([]Bouquet, error) { return x.Bouquets(ctx, radio) })
}
func (a *Auto) Services(ctx context.Context, ref string) ([]Service, error) {
	return run(a, ctx, "services", func(x Adapter) ([]Service, error) { return x.Services(ctx, ref) })
}
func (a *Auto) Zap(ctx context.Context, ref string) error {
	return run0(a, ctx, "zap", func(x Adapter) error { return x.Zap(ctx, ref) })
}
func (a *Auto) Key(ctx context.Context, code int, long bool) error {
	return run0(a, ctx, "key", func(x Adapter) error { return x.Key(ctx, code, long) })
}
func (a *Auto) Volume(ctx context.Context, action string) error {
	return run0(a, ctx, "volume", func(x Adapter) error { return x.Volume(ctx, action) })
}
func (a *Auto) Power(ctx context.Context, state int) error {
	return run0(a, ctx, "power", func(x Adapter) error { return x.Power(ctx, state) })
}
func (a *Auto) Message(ctx context.Context, text string, kind, timeout int) error {
	return run0(a, ctx, "message", func(x Adapter) error { return x.Message(ctx, text, kind, timeout) })
}
func (a *Auto) EPGNow(ctx context.Context, b string) ([]Event, error) {
	return run(a, ctx, "epg/now", func(x Adapter) ([]Event, error) { return x.EPGNow(ctx, b) })
}
func (a *Auto) EPGNext(ctx context.Context, b string) ([]Event, error) {
	return run(a, ctx, "epg/next", func(x Adapter) ([]Event, error) { return x.EPGNext(ctx, b) })
}
func (a *Auto) EPGService(ctx context.Context, ref string) ([]Event, error) {
	return run(a, ctx, "epg/service", func(x Adapter) ([]Event, error) { return x.EPGService(ctx, ref) })
}
func (a *Auto) EPGMulti(ctx context.Context, b string, from, to int64) ([]Event, error) {
	return run(a, ctx, "epg/multi", func(x Adapter) ([]Event, error) { return x.EPGMulti(ctx, b, from, to) })
}
func (a *Auto) EPGSearch(ctx context.Context, q string) ([]Event, error) {
	return run(a, ctx, "epg/search", func(x Adapter) ([]Event, error) { return x.EPGSearch(ctx, q) })
}
func (a *Auto) Timers(ctx context.Context) ([]Timer, error) {
	return run(a, ctx, "timers", func(x Adapter) ([]Timer, error) { return x.Timers(ctx) })
}
func (a *Auto) TimerAdd(ctx context.Context, t TimerRequest) error {
	return run0(a, ctx, "timer add", func(x Adapter) error { return x.TimerAdd(ctx, t) })
}
func (a *Auto) TimerDelete(ctx context.Context, ref string, begin, end int64) error {
	return run0(a, ctx, "timer delete", func(x Adapter) error { return x.TimerDelete(ctx, ref, begin, end) })
}
func (a *Auto) TimerToggle(ctx context.Context, ref string, begin, end int64) error {
	return run0(a, ctx, "timer toggle", func(x Adapter) error { return x.TimerToggle(ctx, ref, begin, end) })
}
func (a *Auto) Movies(ctx context.Context, dir string) (MovieList, error) {
	return run(a, ctx, "movies", func(x Adapter) (MovieList, error) { return x.Movies(ctx, dir) })
}
func (a *Auto) MovieDelete(ctx context.Context, ref string) error {
	return run0(a, ctx, "movie delete", func(x Adapter) error { return x.MovieDelete(ctx, ref) })
}
func (a *Auto) Settings(ctx context.Context) ([]Setting, error) {
	return run(a, ctx, "settings", func(x Adapter) ([]Setting, error) { return x.Settings(ctx) })
}
func (a *Auto) SetSetting(ctx context.Context, key, value string) error {
	return run0(a, ctx, "set setting", func(x Adapter) error { return x.SetSetting(ctx, key, value) })
}
func (a *Auto) ReloadServices(ctx context.Context, mode int) error {
	return run0(a, ctx, "reload", func(x Adapter) error { return x.ReloadServices(ctx, mode) })
}

type shot struct {
	r  io.ReadCloser
	ct string
}

func (a *Auto) Screenshot(ctx context.Context, mode string, width int) (io.ReadCloser, string, error) {
	s, err := run(a, ctx, "screenshot", func(x Adapter) (shot, error) {
		r, ct, err := x.Screenshot(ctx, mode, width)
		return shot{r, ct}, err
	})
	return s.r, s.ct, err
}

// Streams come from enigma2's built-in stream server either way.
func (a *Auto) StreamURL(ref string, port int) string {
	if a.Fallback != nil {
		return a.Fallback.StreamURL(ref, port)
	}
	return a.Bridge.StreamURL(ref, port)
}
func (a *Auto) FileURL(path string) string {
	if a.Fallback != nil {
		return a.Fallback.FileURL(path)
	}
	return ""
}
func (a *Auto) Picon(ctx context.Context, name string) (io.ReadCloser, string, error) {
	if a.Fallback != nil {
		return a.Fallback.Picon(ctx, name)
	}
	return a.Bridge.Picon(ctx, name)
}
