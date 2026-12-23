# NextWebif

> English version: [README.md](README.md)

Modernes Webinterface für enigma2 / OpenATV, als Nachfolger von OpenWebif gedacht.
Es besteht aus **einem einzigen Go-Binary ohne Abhängigkeiten**, in das die SvelteKit-Oberfläche eingebettet ist.
Es läuft direkt auf dem Receiver (Port **8090**) parallel zum bestehenden OpenWebif.

## Funktionen

| Bereich | Was es kann |
|---|---|
| **Übersicht** | Was läuft gerade (mit Live-Screenshot), was kommt danach, Empfangswerte (SNR/AGC/BER), Tuner, Festplatte, Timer, Power-Aktionen, Nachricht auf den TV |
| **Live-TV** | Senderliste mit Jetzt/Danach und Fortschritt, Wiedergabe im Browser (mpegts.js), Umschalten am Receiver, Tonspur-Wahl, Bild-in-Bild, Vollbild, „In VLC öffnen“ |
| **Programmführer** | Zeitraster über 8 Tage mit Jetzt-Linie und 20:15-Sprung, EPG-Suche, Aufnahme/Erinnerung mit einem Klick |
| **Fernbedienung** | Komplette Fernbedienung mit langem Tastendruck und Tastaturbedienung, daneben die Live-Vorschau des TV-Bilds (Alles/OSD/Bild) |
| **Bouquet-Editor** | Drag & Drop (auch aus der Senderliste), Mehrfachauswahl (Shift), Abschnitte/Marker, eigene Namen, Sortieren je Abschnitt, Duplikate entfernen, Verschieben/Kopieren in andere Bouquets, Bouquets anlegen/umbenennen/ausblenden/sortieren, Undo/Redo, automatische Backups, Export/Import (tar.gz), Filter nach Satellit/HD/Free-TV/„in keinem Bouquet“ |
| **Timer** | Liste nach Tagen, An/Aus, Löschen, manuelle Timer mit Wiederholung, Umschalt-Timer |
| **Aufnahmen** | Kacheln oder Liste, im Browser abspielen, auf dem TV abspielen, Download, VLC, Löschen |
| **Einstellungen** | Stream-Modus, Ports, ffmpeg, externer Transcoder, Picon-Ordner, Passwortschutz und ein Experten-Editor für alle `config.*`-Werte von enigma2 |
| **Sprachen** | Deutsch, Englisch, Türkisch, Niederländisch, Französisch, Italienisch, Spanisch, Polnisch – automatisch oder fest in den Einstellungen |
| **Weboberflächen** | OSCam, NCam, CCcam, OpenWebif, Tvheadend & Co. auf der Box werden erkannt und verlinkt |
| **Pakete** | `.ipk` im Browser hochladen, wird im Hintergrund mit `opkg` installiert, mit Live-Ausgabe und Verlauf |

Live-Updates kommen per Server-Sent Events. Die Box wird nur abgefragt, solange ein Browser offen ist.

## Live-TV im Browser

Browser können MPEG-TS nicht direkt abspielen. NextWebif reicht den Stream der Box (Port 8001) durch, und **mpegts.js packt ihn im Browser um**, sodass die Box kaum CPU-Last hat.
Viele Sender senden ihren Ton als MP2 oder AC3, und das spielen nicht alle Browser. Dafür gibt es diese Modi (im Player jederzeit umschaltbar):

- **Direkt**: Standard, keine Last auf der Box
- **Ton umwandeln**: ffmpeg auf der Box kopiert das Bild und wandelt nur den Ton in AAC um (`opkg install ffmpeg`)
- **HW-Transcoding**: Transcoding-Port 8002, falls die Box das kann
- **Extern**: ein ffmpeg-Container, z. B. auf Proxmox (siehe `docker/`), mit vollem H.264-Transcoding für unterwegs

## Deinstallieren

```sh
opkg remove enigma2-plugin-extensions-nextwebif
```

Danach die Oberfläche der Box neu starten, dann ist auch der Menüeintrag weg. Die Einstellungen bleiben in `/etc/nextwebif`. Hatte NextWebif Port 80 übernommen, bekommt OpenWebif ihn automatisch zurück.

## OpenWebif ersetzen

Apps wie vuplusTV, Kodi (Enigma2-Client), dreamDroid oder IPTV-Player sprechen mit dem Webinterface auf Port 80 (`/web/…` als XML, `/api/…` als JSON, dazu `/file`, `/grab`, `/picon`). NextWebif beantwortet diese Anfragen selbst über die Bridge, OpenWebif wird dafür nicht mehr gebraucht.

Einschalten unter **Einstellungen → Verbindung & Sicherheit → Statt OpenWebif nutzen**. Ist OpenWebif installiert, wird es auf Port 8088 verlegt (die Oberfläche der Box startet einmal neu) und NextWebif übernimmt Port 80. Auf seinem eigenen Port 8090 bleibt NextWebif zusätzlich erreichbar. Die Live-Streams kommen weiter direkt vom Stream-Server der Box (Port 8001/8002).

Abgedeckt: Geräteinfo, Sender- und Bouquetlisten, EPG (Jetzt/Danach, Sender, Bouquet, Multi, Suche), aktueller Sender, Umschalten, Fernbedienung, Lautstärke, Power, Nachrichten, Signal, Timer (Liste, Anlegen, per EPG-Eintrag, Ändern, An/Aus, Löschen), Aufnahmen (Liste, Löschen, Streamen, Download), m3u-Playlisten, Screenshots und Picons. Fragt eine App nach etwas, das NextWebif noch nicht kennt, steht das auf derselben Einstellungsseite – gerne als Issue melden.

Ist ein NextWebif-Passwort gesetzt, melden sich Apps per HTTP-Basic-Auth an: beliebiger Benutzer (z. B. `root`) und das NextWebif-Passwort.

## Entwicklung auf dem Mac

Voraussetzungen: Go ≥ 1.22, Node ≥ 20 (`brew install go node`).

```sh
make mock            # baut alles und startet den Demo-Modus mit simuliertem Receiver → http://localhost:8090
make dev             # zweites Terminal: SvelteKit mit Hot-Reload → http://localhost:5173

# gegen die echte Box (OpenWebif muss laufen):
./bin/nextwebif -openwebif http://192.168.1.40 -listen :8090 -config ./bin/config.json
```

Den Demo-Modus kannst du auch ohne Build starten: `./bin/nextwebif-darwin-arm64 -mock`.
Mit installiertem ffmpeg zeigt er sogar ein Testbild im Player.

> Der Bouquet-Editor schreibt direkt in `/etc/enigma2`. Er ist deshalb nur aktiv, wenn NextWebif auf der Box läuft (oder im Demo-Modus).

## Auf den Receiver bringen

Am einfachsten direkt auf der Box (SSH/Telnet):

```sh
wget -qO- https://raw.githubusercontent.com/denuemaster/nextwebif/main/packaging/install.sh | sh
```

Der Installer startet danach die GUI neu, damit das Plugin erscheint (überspringen mit `... | NO_GUI_RESTART=1 sh`).
Beim ersten Aufruf von `http://<box>:8090` legst du ein Passwort fest.

Aus dem Quellcode:

```sh
make ipk                                   # baut bin/enigma2-plugin-extensions-nextwebif_<version>_all.ipk
./packaging/install-to-box.sh 192.168.1.40 # per SSH installieren
```

Oder von Hand: die `.ipk` nach `/tmp` kopieren und `opkg install /tmp/enigma2-plugin-extensions-nextwebif_*.ipk` ausführen.
Das Paket enthält Binaries für ARMv7 (Vu+ 4K, also auch die Duo 4K SE), ARM64 und MIPS. Bei der Installation bleibt nur das passende übrig.
Danach läuft NextWebif als Dienst (`/etc/init.d/nextwebif {start|stop|restart|status}`) unter `http://<box>:8090`.
Im Plugin-Menü zeigt **NextWebif** die Adresse auch am TV an.

Die Konfiguration liegt in `/etc/nextwebif/config.json`, die Bouquet-Backups in `/etc/nextwebif/backups/` und das Log in `/tmp/nextwebif.log`.

## Aufbau

```
server/                Go-Backend (nur Standardbibliothek)
  internal/enigma/     Adapter-Schnittstelle: OpenWebif-API (echte Box) und Mock
  internal/bouquet/    lamedb/lamedb5-Parser, Bouquet-Lesen/-Schreiben, Backups
  internal/app/        HTTP-API, SSE, Stream-Proxy, ffmpeg, Picons, Auth, eingebettete UI
web/                   SvelteKit 3 + Svelte 5 (SPA, adapter-static)
plugin/                enigma2-Plugin (Python): Adresse anzeigen und Dienst neu starten
packaging/             ipk-Build, Init-Skript, SSH-Installer
docker/                externer Remux-/Transcoding-Dienst (nextwebif -remux)
```

Steuerung, EPG und Timer laufen über die eigene Bridge im enigma2-Plugin (Unix-Socket `/var/run/nextwebif-bridge.sock`).
Bouquets, Streams, Picons und Aufnahmen bedient NextWebif selbst.
Seit 0.4.0 spricht NextWebif über ein eigenes enigma2-Plugin (Bridge) direkt mit dem Receiver. OpenWebif wird nicht mehr gebraucht und dient nur noch als Ausweichlösung.

## Tests

```sh
cd server && go test ./...     # Bouquet-Roundtrip, lamedb4/5, Store, OpenWebif-Parsing
cd web && npm run check        # TypeScript/Svelte
```
