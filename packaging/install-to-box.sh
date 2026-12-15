#!/bin/sh
# Installs the freshly built package on the receiver via SSH.
#   ./packaging/install-to-box.sh 192.168.1.40
set -e
BOX="${1:?Bitte IP der Box angeben, z. B. ./packaging/install-to-box.sh 192.168.1.40}"
cd "$(dirname "$0")/.."
IPK=$(ls -t bin/enigma2-plugin-extensions-nextwebif_*_all.ipk 2>/dev/null | head -1)
[ -n "$IPK" ] || { echo "Kein Paket gefunden – erst 'make ipk' ausführen."; exit 1; }
echo "Kopiere $IPK nach root@$BOX …"
scp -O "$IPK" "root@$BOX:/tmp/nextwebif.ipk" 2>/dev/null || scp "$IPK" "root@$BOX:/tmp/nextwebif.ipk"
ssh "root@$BOX" "opkg install --force-reinstall /tmp/nextwebif.ipk && rm /tmp/nextwebif.ipk"
echo "Fertig: http://$BOX:8090"
