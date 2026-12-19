// NextWebif – a modern web interface for enigma2 / OpenATV receivers.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/app"
	"github.com/denuemaster/nextwebif/server/internal/bouquet"
	"github.com/denuemaster/nextwebif/server/internal/enigma"
)

func main() {
	cfgPath := flag.String("config", "/etc/nextwebif/config.json", "path of the config file")
	listen := flag.String("listen", "", "listen address, e.g. :8090")
	mock := flag.Bool("mock", false, "demo mode with a simulated receiver")
	owif := flag.String("openwebif", "", "OpenWebif base URL, e.g. http://192.168.1.40")
	settings := flag.String("settings", "", "enigma2 settings directory (bouquets, lamedb)")
	backend := flag.String("backend", "", "auto | bridge | openwebif")
	remux := flag.Bool("remux", false, "run only the external ffmpeg remux service (for Docker)")
	flag.Parse()

	if *remux {
		addr := *listen
		if addr == "" {
			addr = ":8787"
		}
		log.Printf("NextWebif Remux-Dienst auf %s", addr)
		log.Fatal(http.ListenAndServe(addr, app.RemuxHandler("ffmpeg")))
	}

	cfg, err := app.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if *owif != "" {
		cfg.OpenWebifURL = *owif
	}
	if *settings != "" {
		cfg.SettingsDir = *settings
	}
	if *mock {
		cfg.Mock = true
	}
	if *backend != "" {
		cfg.Backend = *backend
	}

	var e2 enigma.Adapter
	var store *bouquet.Store
	var owAdapter *enigma.OpenWebif
	if cfg.Mock {
		dir := *settings
		if dir == "" {
			dir = filepath.Join(os.TempDir(), "nextwebif-demo")
		}
		if _, err := os.Stat(filepath.Join(dir, "bouquets.tv")); os.IsNotExist(err) {
			if err := bouquet.WriteDemoSettings(dir); err != nil {
				log.Fatalf("demo settings: %v", err)
			}
		}
		cfg.SettingsDir = dir
		cfg.BackupDir = filepath.Join(dir, "backups")
		store = bouquet.NewStore(cfg.SettingsDir, cfg.BackupDir)
		e2 = enigma.NewMock(store)
		log.Printf("Demo-Modus, Einstellungen in %s", dir)
	} else {
		store = bouquet.NewStore(cfg.SettingsDir, cfg.BackupDir)
		ow, err := enigma.NewOpenWebif(cfg.OpenWebifURL, cfg.OpenWebifUser, cfg.OpenWebifPassword)
		if err != nil {
			log.Fatalf("openwebif: %v", err)
		}
		owAdapter = ow
		switch cfg.Backend {
		case "openwebif":
			e2 = ow
		case "bridge":
			e2 = enigma.NewAuto(enigma.NewBridge(cfg.BridgeSocket), nil)
		default:
			e2 = enigma.NewAuto(enigma.NewBridge(cfg.BridgeSocket), ow)
		}
		if !store.Available() {
			log.Printf("Hinweis: %s enthält keine bouquets.tv – Bouquet-Editor deaktiviert", cfg.SettingsDir)
		}
	}

	srv := app.New(cfg, e2, store)
	if owAdapter != nil {
		srv.OW = owAdapter
	}
	srv.StartWebif()
	hs := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("NextWebif %s läuft auf %s (Adapter: %s)", app.Version, cfg.Listen, e2.Name())
		if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = hs.Shutdown(ctx)
}
