# Changelog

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
