#!/bin/sh
# NextWebif installer – run on the receiver (telnet/SSH):
#   wget -qO- https://raw.githubusercontent.com/denuemaster/nextwebif/main/packaging/install.sh | sh
set -e
URL="https://github.com/denuemaster/nextwebif/releases/latest/download/nextwebif.ipk"
TMP=/tmp/nextwebif.ipk
echo "NextWebif: downloading latest release …"
if command -v curl >/dev/null 2>&1; then
	curl -fsSL -o "$TMP" "$URL"
else
	wget -q -O "$TMP" "$URL"
fi
opkg install --force-reinstall "$TMP"
rm -f "$TMP"
