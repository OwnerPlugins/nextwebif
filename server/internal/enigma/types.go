// Package enigma abstracts access to an enigma2 receiver.
//
// The Adapter interface is implemented by the OpenWebif adapter (talks to the
// JSON API that every OpenATV image ships) and by a Mock adapter that simulates
// a receiver for development without hardware.
package enigma

import (
	"context"
	"io"
)

type Status struct {
	ServiceRef  string `json:"serviceRef"`
	ServiceName string `json:"serviceName"`
	Event       *Event `json:"event,omitempty"`
	Volume      int    `json:"volume"`
	Muted       bool   `json:"muted"`
	Standby     bool   `json:"standby"`
	Recording   bool   `json:"recording"`
}

type Tuner struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// What the tuner is busy with right now (service names, empty when idle).
	Live   string `json:"live,omitempty"`
	Rec    string `json:"rec,omitempty"`
	Stream string `json:"stream,omitempty"`
}

type Disk struct {
	Model    string `json:"model"`
	Mount    string `json:"mount"`
	Capacity string `json:"capacity"`
	Free     string `json:"free"`
}

type Iface struct {
	Name string `json:"name"`
	IP   string `json:"ip"`
	Mac  string `json:"mac"`
}

type DeviceInfo struct {
	Brand   string  `json:"brand"`
	Model   string  `json:"model"`
	Chipset string  `json:"chipset"`
	Image   string  `json:"image"`
	Enigma  string  `json:"enigma"`
	Kernel  string  `json:"kernel"`
	Webif   string  `json:"webif"`
	Uptime  string  `json:"uptime"`
	Tuners  []Tuner `json:"tuners"`
	Disks   []Disk  `json:"disks"`
	Ifaces  []Iface `json:"ifaces"`
	// Transcoding: the box has a hardware encoder (stream port 8002).
	Transcoding bool `json:"transcoding"`
}

type Bouquet struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

type Service struct {
	Ref    string `json:"ref"`
	Name   string `json:"name"`
	Number int    `json:"number,omitempty"`
	Marker bool   `json:"marker,omitempty"`
}

type Event struct {
	ID          int    `json:"id"`
	ServiceRef  string `json:"serviceRef"`
	ServiceName string `json:"serviceName"`
	Title       string `json:"title"`
	Short       string `json:"short"`
	Long        string `json:"long"`
	Begin       int64  `json:"begin"`
	Duration    int64  `json:"duration"`
}

type Timer struct {
	ServiceRef  string `json:"serviceRef"`
	ServiceName string `json:"serviceName"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Begin       int64  `json:"begin"`
	End         int64  `json:"end"`
	State       int    `json:"state"` // 0 waiting, 1 prepared, 2 running, 3 ended
	Disabled    bool   `json:"disabled"`
	Repeated    int    `json:"repeated"`
	EventID     int    `json:"eventId"`
	Justplay    bool   `json:"justplay"`
}

type TimerRequest struct {
	ServiceRef  string `json:"serviceRef"`
	EventID     int    `json:"eventId,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Begin       int64  `json:"begin,omitempty"`
	End         int64  `json:"end,omitempty"`
	Justplay    bool   `json:"justplay,omitempty"`
	Repeated    int    `json:"repeated,omitempty"`
}

type Movie struct {
	Ref         string `json:"ref"`
	Filename    string `json:"filename"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Service     string `json:"service"`
	Begin       int64  `json:"begin"`
	Length      string `json:"length"`
	Size        int64  `json:"size"`
}

type MovieList struct {
	Directory string   `json:"directory"`
	Folders   []string `json:"folders"`
	Movies    []Movie  `json:"movies"`
}

type Signal struct {
	SNR int    `json:"snr"`
	DB  string `json:"db"`
	AGC int    `json:"agc"`
	BER int    `json:"ber"`
}

type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Adapter is everything the web interface needs from the receiver.
type Adapter interface {
	Name() string
	Status(ctx context.Context) (Status, error)
	Info(ctx context.Context) (DeviceInfo, error)
	Tuners(ctx context.Context) ([]Tuner, error)
	Signal(ctx context.Context) (Signal, error)

	Bouquets(ctx context.Context, radio bool) ([]Bouquet, error)
	Services(ctx context.Context, bouquetRef string) ([]Service, error)

	Zap(ctx context.Context, ref string) error
	Key(ctx context.Context, code int, long bool) error
	Volume(ctx context.Context, action string) error // up, down, mute, set0..set100
	Power(ctx context.Context, state int) error      // 0 toggle standby, 1 deep standby, 2 reboot, 3 restart gui, 4 wakeup, 5 standby
	Message(ctx context.Context, text string, kind, timeout int) error

	EPGNow(ctx context.Context, bouquetRef string) ([]Event, error)
	EPGNext(ctx context.Context, bouquetRef string) ([]Event, error)
	EPGService(ctx context.Context, ref string) ([]Event, error)
	EPGMulti(ctx context.Context, bouquetRef string, from, to int64) ([]Event, error)
	EPGSearch(ctx context.Context, query string) ([]Event, error)

	Timers(ctx context.Context) ([]Timer, error)
	TimerAdd(ctx context.Context, t TimerRequest) error
	TimerDelete(ctx context.Context, ref string, begin, end int64) error
	TimerToggle(ctx context.Context, ref string, begin, end int64) error

	Movies(ctx context.Context, dir string) (MovieList, error)
	MovieDelete(ctx context.Context, ref string) error

	Settings(ctx context.Context) ([]Setting, error)
	SetSetting(ctx context.Context, key, value string) error

	ReloadServices(ctx context.Context, mode int) error
	Screenshot(ctx context.Context, mode string, width int) (io.ReadCloser, string, error)

	// StreamURL returns the upstream MPEG-TS URL for a service (live) or a
	// recording file.
	StreamURL(ref string, port int) string
	FileURL(path string) string
	Picon(ctx context.Context, name string) (io.ReadCloser, string, error)
}
