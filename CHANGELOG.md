# Changelog

## 0.8.0
- **Multilingual interface**: Deutsch, English, Türkçe, Nederlands, Français, Italiano, Español, Polski. Einstellungen → Sprache: automatic (browser language) or a fixed language for all devices; dates and weekdays follow the language. Translations other than German were made by machine – improvements welcome (`web/src/lib/i18n/*.json`, the German text is the key)

## 0.7.0
- **Other web interfaces on the box are linked**: NextWebif finds OSCam, NCam, CCcam, GBox, OpenWebif, Tvheadend, MiniDLNA, Transmission, xupnpd, pyLoad and plain web servers from their listening ports and links them in the sidebar („Auf der Box") and on the overview. OSCam/NCam: port and HTTPS are read from the `[webif]` section of `oscam.conf`/`ncam.conf`

## 0.6.2
- **Stream relay** (OpenATV softcam stream relay, oscam-emu/icam): services in `/etc/enigma2/whitelist_streamrelay` are streamed from the relay (port 17999, or whatever is set in the softcam settings) instead of port 8001 – in the browser player and in m3u playlists for apps. Fixes scrambled/black pictures on softcam-descrambled channels with a stream relay setup
- The current service is reported with its normal reference while it plays through the relay

## 0.6.1
- Clean uninstall: `opkg remove` now also deletes the `.pyc` files enigma2 compiled, so the menu entry under Erweiterungen is gone after the GUI restart. If NextWebif had taken over port 80, OpenWebif is moved back to it. `purge` also deletes `/etc/nextwebif`

## 0.6.0
- **Replaces OpenWebif**: NextWebif answers the OpenWebif interface that apps use (vuplusTV, Kodi Enigma2 client, dreamDroid, IPTV players): `/web/…` XML and `/api/…` JSON for device info, services, EPG, zapping, remote, volume, power, messages, signal, timers and recordings, plus m3u playlists, `/file`, `/grab` and `/picon`. Unknown requests are listed in the settings
- **Port 80**: Einstellungen → Verbindung & Sicherheit → „Statt OpenWebif nutzen". Moves OpenWebif to port 8088 (if installed) and serves NextWebif on port 80; port 8090 keeps working as a fallback
- Apps log in with HTTP basic auth (any user, NextWebif password) when a password is set

## 0.5.0
- **Install packages from the browser**: Einstellungen → Pakete. Drop an `.ipk`, it is installed with `opkg` in the background with live output, optional reinstall, history of the last installs and a GUI-restart button. Works for NextWebif updates too (the install survives NextWebif restarting itself)

## 0.4.5
- New app icon: plugin icon in the enigma2 plugin browser, favicon, home-screen icon for iPhone/iPad

## 0.4.4
- Tuner usage shows streams again (browser, VLC, other receivers) – also while the box is in standby
- A running stream is no longer reported as a recording
- Streams are detected via enigma2's tuner use mask (OpenATV 8 keeps them out of the recording list); /debug/tuners in the bridge for bug reports

## 0.4.1
- **HLS playback for Safari, iPhone and iPad**: the live stream is cut into short segments on the box (no transcoding) and played by Apple's own player – fixes the picture appearing and disappearing after zapping. Player menu → Wiedergabe: Automatisch / HLS / MSE
- MSE player (Chrome, Firefox) is calmer: no more seeking inside the buffer, gentler live sync
- Standby: no more false "no connection to enigma2" – a busy enigma2 (EPG import etc.) is tolerated, the status recovers reliably once the box answers again

## 0.4.0
- **Native enigma2 bridge**: the NextWebif plugin now talks to enigma2 directly (status, channel lists, EPG, zapping, remote keys, volume, power, timers, recordings, all `config.*` settings, tuner usage, signal). OpenWebif is no longer required
- Automatic fallback: if the bridge is not running yet or an enigma2 API is missing on an image, NextWebif uses OpenWebif for that call
- Settings → Verbindung: choose Automatisch / Nur Bridge / Nur OpenWebif, shows the active backend

## 0.3.1
- Correct address after install and in the plugin when a VPN (WireGuard/OpenVPN) is active: tunnel interfaces are ignored, all LAN addresses are shown
- Installer restarts the GUI so the plugin shows up right away (`NO_GUI_RESTART=1` to skip)
- Dashboard shows which tuners are busy (live, recording, streaming) and the tuner of the live picture

## 0.3.0
- First-run setup with password (or explicit open mode), CSRF protection for all writes
- GitHub release builds, installer script, English README

## 0.2.0
- Apple-style redesign (system font, grouped surfaces, iOS tab bar)
- Persistent player with docked and mini mode, swipe to zap, channel OSD
- Safari: fresh video element per stream, rate-based live sync, stall watchdog
- Automatic fallback to box transcoding / ffmpeg when the browser can't play the audio
- Remote: touch surface, number pad sheet, more-keys sheet

## 0.1.0
- Initial version: dashboard, live TV, EPG, remote, bouquet editor, timers, recordings, settings
