package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type StreamConfig struct {
	// Mode: "direct" (box stream remuxed in the browser), "ffmpeg" (audio to
	// AAC with ffmpeg on the box, video copied), "transcode" (hardware
	// transcoding port of the box) or "external" (ffmpeg container).
	Mode          string `json:"mode"`
	Port          int    `json:"port"`
	TranscodePort int    `json:"transcodePort"`
	FFmpegPath    string `json:"ffmpegPath"`
	AudioBitrate  string `json:"audioBitrate"`
	// ExternalURL is a template, {url} is replaced by the escaped upstream URL,
	// {ref} by the escaped service reference.
	ExternalURL string `json:"externalUrl"`
	// PublicHost is used in M3U playlists for external players. Empty = host
	// the browser used.
	PublicHost string `json:"publicHost"`
}

type Config struct {
	Listen string `json:"listen"`
	Mock   bool   `json:"mock"`
	// Backend: "auto" (bridge, falls back to OpenWebif), "bridge" or "openwebif"
	Backend      string `json:"backend"`
	BridgeSocket string `json:"bridgeSocket"`
	OpenWebifURL string `json:"openwebifUrl"`
	// Port80: also serve on WebifPort (80) as the box's main web interface,
	// OpenWebif moved to OpenWebifMovedPort
	Language           string   `json:"language,omitempty"` // UI language: auto or a code
	Port80             bool     `json:"port80,omitempty"`
	WebifPort          int      `json:"webifPort,omitempty"`
	OpenWebifMovedPort int      `json:"openwebifMovedPort,omitempty"`
	OpenWebifUser      string   `json:"openwebifUser"`
	OpenWebifPassword  string   `json:"openwebifPassword,omitempty"`
	SettingsDir        string   `json:"settingsDir"`
	BackupDir          string   `json:"backupDir"`
	PiconDirs          []string `json:"piconDirs"`
	MediaRoots         []string `json:"mediaRoots"`
	AutoReload         bool     `json:"autoReload"`
	Password           string   `json:"password,omitempty"`
	// SetupDone is set once the first-run dialog was completed (password set
	// or consciously left open).
	SetupDone     bool         `json:"setupDone"`
	SessionSecret string       `json:"sessionSecret,omitempty"`
	Stream        StreamConfig `json:"stream"`

	path string
	mu   sync.Mutex
}

func DefaultConfig() *Config {
	return &Config{
		Listen:       ":8090",
		Backend:      "auto",
		OpenWebifURL: "http://127.0.0.1",
		SettingsDir:  "/etc/enigma2",
		BackupDir:    "/etc/nextwebif/backups",
		PiconDirs: []string{
			"/usr/share/enigma2/picon", "/media/hdd/picon", "/media/usb/picon", "/media/mmc/picon",
			"/media/hdd/XPicons/picon", "/picon",
		},
		MediaRoots: []string{"/media", "/hdd", "/autofs"},
		AutoReload: true,
		Stream: StreamConfig{
			Mode: "direct", Port: 8001, TranscodePort: 8002, FFmpegPath: "ffmpeg", AudioBitrate: "192k",
			ExternalURL: "http://192.168.1.10:8787/remux?url={url}",
		},
	}
}

// LoadConfig reads path (if it exists) over the defaults.
func LoadConfig(path string) (*Config, error) {
	c := DefaultConfig()
	c.path = path
	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			if err := json.Unmarshal(data, c); err != nil {
				return nil, err
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if c.SessionSecret == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		c.SessionSecret = hex.EncodeToString(b)
		// persist right away: password hashes depend on the secret
		if c.path != "" {
			_ = c.Save()
		}
	}
	return c, nil
}

func (c *Config) Save() error {
	if c.path == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.path)
}
