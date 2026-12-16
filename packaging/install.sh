#!/bin/sh
# NextWebif installer – run on the receiver (telnet/SSH):
#   wget -qO- https://raw.githubusercontent.com/denuemaster/nextwebif/main/packaging/install.sh | sh
# Without the automatic GUI restart:
#   wget -qO- https://raw.githubusercontent.com/denuemaster/nextwebif/main/packaging/install.sh | NO_GUI_RESTART=1 sh
set -e
URL="https://github.com/denuemaster/nextwebif/releases/latest/download/nextwebif.ipk"
TMP=/tmp/nextwebif.ipk
echo "NextWebif: lade die neueste Version …"
if command -v curl >/dev/null 2>&1; then
	curl -fsSL -o "$TMP" "$URL"
else
	wget -q -O "$TMP" "$URL"
fi
opkg install --force-reinstall "$TMP"
rm -f "$TMP"

# enigma2 only picks up new plugins after a GUI restart
if [ -z "$NO_GUI_RESTART" ]; then
	echo "GUI wird in 5 Sekunden neu gestartet (Abbrechen mit Strg+C) …"
	sleep 5
	if ! wget -q -O /dev/null "http://127.0.0.1/api/powerstate?newstate=3" 2>/dev/null; then
		killall -9 enigma2 2>/dev/null || true
	fi
	echo "GUI-Neustart ausgelöst. Das Plugin „NextWebif“ erscheint danach im Plugin-Menü."
fi
