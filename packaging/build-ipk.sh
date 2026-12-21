#!/bin/sh
# Builds an opkg package (ipk) for enigma2 boxes.
# One "all" package containing ARMv7 (Vu+ 4K, Dreambox One/Two, GigaBlue 4K …),
# ARM64 and MIPS binaries; postinst keeps the one matching the box.
set -e
cd "$(dirname "$0")/.."
VERSION="${VERSION:-0.1.0}"
PKG=enigma2-plugin-extensions-nextwebif
OUT="$PWD/bin"
W="$(mktemp -d)"
trap 'rm -rf "$W"' EXIT

mkdir -p "$W/data/usr/share/nextwebif/bin" "$W/data/etc/init.d" \
	"$W/data/usr/lib/enigma2/python/Plugins/Extensions/NextWebif" "$W/control"
for a in armv7 arm64 mipsel; do
	[ -f "bin/nextwebif-linux-$a" ] && cp "bin/nextwebif-linux-$a" "$W/data/usr/share/nextwebif/bin/"
done
cp packaging/files/nextwebif.init "$W/data/etc/init.d/nextwebif"
cp packaging/files/lan-ip "$W/data/usr/share/nextwebif/lan-ip"
chmod 755 "$W/data/usr/share/nextwebif/lan-ip"
chmod 755 "$W/data/etc/init.d/nextwebif" "$W/data/usr/share/nextwebif/bin/"*
cp plugin/NextWebif/*.py plugin/NextWebif/*.png "$W/data/usr/lib/enigma2/python/Plugins/Extensions/NextWebif/"

SIZE=$(du -sk "$W/data" | cut -f1)
cat > "$W/control/control" <<EOF
Package: $PKG
Version: $VERSION
Architecture: all
Section: extra
Priority: optional
Maintainer: denuemaster <https://github.com/denuemaster/nextwebif>
Installed-Size: $SIZE
Suggests: ffmpeg
Description: NextWebif – modernes Webinterface für enigma2/OpenATV
 Live-TV im Browser, Fernbedienung, EPG, Timer, Aufnahmen und Bouquet-Editor.
 Läuft auf Port 8090 neben OpenWebif.
EOF

cat > "$W/control/postinst" <<'EOF'
#!/bin/sh
[ -n "$D" ] && exit 0
case "$(uname -m)" in
	aarch64|arm64) A=arm64 ;;
	arm*) A=armv7 ;;
	mips*) A=mipsel ;;
	*) A=armv7 ;;
esac
cp -f /usr/share/nextwebif/bin/nextwebif-linux-$A /usr/bin/nextwebif
chmod 755 /usr/bin/nextwebif
rm -f /usr/share/nextwebif/bin/nextwebif-linux-*
mkdir -p /etc/nextwebif
command -v update-rc.d >/dev/null && update-rc.d nextwebif defaults 95 >/dev/null 2>&1
/etc/init.d/nextwebif restart >/dev/null 2>&1
# LAN addresses only – skip VPN/tunnel/container interfaces (tun, wg, tap …)
IPS=$(/usr/share/nextwebif/lan-ip 2>/dev/null)
echo ""
echo "  NextWebif ist installiert:"
if [ -n "$IPS" ]; then
	for ip in $IPS; do echo "    http://$ip:8090"; done
else
	echo "    http://<IP-der-Box>:8090"
fi
echo ""
echo "  Damit der Eintrag im Plugin-Menü erscheint, ist ein GUI-Neustart nötig."
echo ""
exit 0
EOF

cat > "$W/control/prerm" <<'EOF'
#!/bin/sh
[ -n "$D" ] && exit 0
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
	# NextWebif had taken over port 80: give it back to OpenWebif while the
	# bridge inside enigma2 is still there to change the setting
	if grep -q '"port80": *true' /etc/nextwebif/config.json 2>/dev/null && grep -q '"openwebifMovedPort": *[1-9]' /etc/nextwebif/config.json 2>/dev/null; then
		python3 - <<'PY' >/dev/null 2>&1 && echo "  OpenWebif läuft nach dem GUI-Neustart wieder auf Port 80."
import json, socket
s = socket.socket(socket.AF_UNIX)
s.settimeout(10)
s.connect("/var/run/nextwebif-bridge.sock")
b = json.dumps({"key": "config.OpenWebif.port", "value": "80"}).encode()
s.sendall(b"POST /settings HTTP/1.0\r\nHost: bridge\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n" % len(b) + b)
d = b""
while True:
    c = s.recv(4096)
    if not c:
        break
    d += c
assert b'"ok": true' in d
PY
	fi
fi
/etc/init.d/nextwebif stop >/dev/null 2>&1
exit 0
EOF

cat > "$W/control/postrm" <<'EOF'
#!/bin/sh
[ -n "$D" ] && exit 0
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
	rm -f /usr/bin/nextwebif /var/run/nextwebif-bridge.sock
	command -v update-rc.d >/dev/null && update-rc.d -f nextwebif remove >/dev/null 2>&1
	# enigma2 compiles the plugin to .pyc files that opkg does not know
	# about – without them gone the menu entry would survive the removal
	rm -rf /usr/lib/enigma2/python/Plugins/Extensions/NextWebif /usr/share/nextwebif
	rm -rf /tmp/nextwebif-pkg
	[ "$1" = "purge" ] && rm -rf /etc/nextwebif
	echo ""
	echo "  NextWebif wurde entfernt. Nach einem GUI-Neustart ist auch der Menüeintrag weg."
	echo "  Einstellungen bleiben in /etc/nextwebif (löschen mit: rm -rf /etc/nextwebif)."
	echo ""
fi
exit 0
EOF
chmod 755 "$W/control/postinst" "$W/control/prerm" "$W/control/postrm"

if tar --version 2>/dev/null | grep -q bsdtar; then OWN="--uid 0 --gid 0"; else OWN="--owner=0 --group=0"; fi
export COPYFILE_DISABLE=1  # no macOS ._ files
echo "2.0" > "$W/debian-binary"
( cd "$W/control" && tar $OWN -czf ../control.tar.gz . )
( cd "$W/data" && tar $OWN -czf ../data.tar.gz . )
IPK="$OUT/${PKG}_${VERSION}_all.ipk"
rm -f "$IPK"
( cd "$W" && ar rc "$IPK" debian-binary control.tar.gz data.tar.gz )
echo "Paket: $IPK ($(du -h "$IPK" | cut -f1))"
