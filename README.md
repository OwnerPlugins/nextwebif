# NextWebif

**A modern web interface for enigma2 receivers (OpenATV & friends).**
Watch live TV in the browser, zap and use the remote from your phone, browse the EPG, manage timers and recordings, and edit bouquets with drag & drop.

> Deutsche Version: [README.de.md](README.de.md)

![Live TV](docs/screenshots/live-tv.png)

<p align="center"><img src="docs/screenshots/mobile.png" width="560" alt="Phone: live TV and remote"></p>

NextWebif ships as **a single static binary** (Go, no runtime dependencies) with the SvelteKit UI embedded. It runs on the receiver on port **8090**, next to the classic OpenWebif.

> **Status: beta.** So far it has been tested on one box (Vu+ Duo 4K SE, OpenATV 8). Reports from other boxes are very welcome. Please open a [box compatibility report](../../issues/new?template=box-report.md).

## Features

- **Live TV in the browser**
  - Plays in any modern browser, including Safari on iPhone and iPad.
  - Swipe over the picture to zap.
  - The stream keeps playing as a mini player while you move around the app.
  - Three ways to get the stream into the browser:
    - **Original**: the stream from the box, repackaged in the browser. Hardly any CPU load on the box.
    - **Transcoded**: the box's hardware encoder, where the box has one.
    - **Audio conversion**: ffmpeg on the box converts only the sound.

    If the browser can't play a channel's audio (MP2/AC3), NextWebif switches to another mode automatically.
- **Remote control**
  - A touch surface like the Apple TV Remote app (swipe to move, tap for OK), or classic arrow keys.
  - Number pad, colour keys, long press, keyboard shortcuts.
  - A live screenshot of the TV.
- **EPG**: 8-day grid with a "now" line, search, one-click recording.
- **Bouquet editor**
  - Drag & drop, also from the list of all channels, plus multi-select.
  - Markers, custom names, sorting, duplicate removal, move or copy to other bouquets.
  - Hide or reorder bouquets, undo/redo.
  - Automatic backups, export and import.
- **Timers & recordings**: repeating timers, zap timers, play recordings in the browser or on the TV, download.
- **Settings**: stream options, picon folders, password, and an expert editor for every enigma2 `config.*` value.
- **Languages**: German, English, Turkish, Dutch, French, Italian, Spanish, Polish – automatic or fixed in the settings. Translation fixes welcome in `web/src/lib/i18n/`.
- **Other web interfaces**: OSCam, NCam, CCcam, OpenWebif, Tvheadend & co. running on the box are detected and linked.
- **Packages**: upload an `.ipk` in the browser, it is installed with `opkg` in the background with live output.
- **Secure by default**: on first start NextWebif asks for a password. Requests that change something are protected against CSRF.

| Dashboard | EPG | Bouquet editor |
|---|---|---|
| ![](docs/screenshots/dashboard.png) | ![](docs/screenshots/epg.png) | ![](docs/screenshots/bouquet-editor.png) |

## Installation

Open a shell on the receiver (SSH or telnet) and run:

```sh
wget -qO- https://raw.githubusercontent.com/denuemaster/nextwebif/main/packaging/install.sh | sh
```

Or download `nextwebif.ipk` from the [latest release](../../releases/latest) and run `opkg install /tmp/nextwebif.ipk`.

The installer restarts the GUI afterwards so the plugin appears (skip with `... | NO_GUI_RESTART=1 sh`).
Then open `http://<receiver-ip>:8090` and set a password.
The plugin menu entry **NextWebif** on the TV shows the address as well.

| | |
|---|---|
| Service | `/etc/init.d/nextwebif {start\|stop\|restart\|status}` |
| Config | `/etc/nextwebif/config.json` |
| Bouquet backups | `/etc/nextwebif/backups/` |
| Log | `/tmp/nextwebif.log` |
| Uninstall | `opkg remove enigma2-plugin-extensions-nextwebif`, then restart the GUI. Settings stay in `/etc/nextwebif`; if NextWebif had taken over port 80, OpenWebif gets it back |

**Optional:** `opkg install ffmpeg` enables the audio-conversion mode.

### Compatibility

| | |
|---|---|
| Images | OpenATV (tested: 8.0). Others that ship OpenWebif (OpenPLi, OpenViX, OpenBH …) should work but are untested |
| CPUs | ARMv7 (most 4K boxes), ARM64, MIPS. The package picks the right binary |
| Requires | Nothing else. NextWebif talks to enigma2 through its own plugin (bridge). If OpenWebif is installed it is used as a fallback |
| Not supported | DreamOS (Dreambox One/Two/Seven) |

## Replacing OpenWebif

Apps such as vuplusTV, Kodi's Enigma2 client, dreamDroid or IPTV players talk to the web interface on port 80 (`/web/…` XML, `/api/…` JSON, `/file`, `/grab`, `/picon`). NextWebif answers these requests itself, from the native bridge – OpenWebif is not needed anymore.

Turn it on under **Einstellungen → Verbindung & Sicherheit → Statt OpenWebif nutzen**. If OpenWebif is installed it is moved to port 8088 (the GUI restarts once) and NextWebif takes over port 80. NextWebif stays reachable on its own port 8090 as a fallback. Live streams still come straight from enigma2's stream server on port 8001/8002.

Covered: device info, service and bouquet lists, EPG (now/next, service, bouquet, multi, search), current service, zapping, remote keys, volume, power, messages, signal, timers (list, add, add by event, change, toggle, delete), recordings (list, delete, stream, download), m3u playlists, screenshots and picons. If an app asks for something NextWebif does not know yet, it shows up in the same settings page – please open an issue with it.

With a NextWebif password set, apps log in with HTTP basic auth: any user name (e.g. `root`) and the NextWebif password.

## Development

Requirements: Go ≥ 1.22, Node ≥ 20.

```sh
make mock     # build everything and start a simulated receiver on http://localhost:8090
make dev      # SvelteKit dev server with hot reload on http://localhost:5173 (proxies /api to :8090)
make test     # Go tests + svelte-check
make ipk      # build the opkg package into bin/

# run against a real box from your computer:
./bin/nextwebif -openwebif http://192.168.1.40 -config ./bin/config.json
```

```
server/            Go backend (standard library only)
  internal/enigma/   receiver adapter: OpenWebif API + mock
  internal/bouquet/  lamedb/lamedb5 parser, bouquet read/write, backups
  internal/app/      HTTP API, SSE, stream proxy, ffmpeg, picons, auth, embedded UI
web/               SvelteKit + Svelte 5 single-page app
plugin/            enigma2 plugin: JSON bridge into enigma2 (Unix socket) + menu entry
packaging/         ipk build, init script, installers
docker/            optional external remux/transcode service (nextwebif -remux)
```

Releases are built by GitHub Actions when a tag like `v0.3.0` is pushed.

## Roadmap

- HLS output for AirPlay / Chromecast
- Multi-room: several boxes in one interface
- Translations (UI is German for now)

## License

[GPL-3.0](LICENSE). NextWebif is an independent project and not affiliated with OpenATV, OpenWebif or Vu+.
