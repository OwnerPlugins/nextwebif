# -*- coding: utf-8 -*-
# NextWebif – enigma2 plugin entry: shows the address and (re)starts the service.
import json
import os
import socket

from Plugins.Plugin import PluginDescriptor
from Screens.MessageBox import MessageBox

CONFIG = "/etc/nextwebif/config.json"
INIT = "/etc/init.d/nextwebif"


def _port():
	try:
		with open(CONFIG) as f:
			listen = json.load(f).get("listen", ":8090")
		return int(listen.rsplit(":", 1)[-1])
	except Exception:
		return 8090


VPN_PREFIXES = ("lo", "tun", "tap", "wg", "ppp", "docker", "veth", "br-", "zt", "tailscale", "ipsec", "vti", "gre", "sit")


def _ips():
	"""LAN IPv4 addresses of the box. VPN/tunnel interfaces are ignored, so an
	active WireGuard/OpenVPN connection does not hide the real address."""
	ips = []
	# 1) what enigma2's own network setup knows (eth0, wlan0 …)
	try:
		from Components.Network import iNetwork
		for iface in iNetwork.getConfiguredAdapters():
			if iface.startswith(VPN_PREFIXES):
				continue
			ip = iNetwork.getAdapterAttribute(iface, "ip")
			if ip and ip != [0, 0, 0, 0]:
				ips.append("%d.%d.%d.%d" % tuple(ip))
	except Exception:
		pass
	# 2) fallback: helper script shipped with the package
	if not ips:
		try:
			out = os.popen("/usr/share/nextwebif/lan-ip 2>/dev/null").read()
			ips = [l.strip() for l in out.splitlines() if l.strip()]
		except Exception:
			pass
	# 3) last resort: address of the default route
	if not ips:
		s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
		try:
			s.connect(("192.168.255.255", 1))  # no packet is sent
			ips = [s.getsockname()[0]]
		except Exception:
			pass
		finally:
			s.close()
	return ips or ["IP-der-Box"]


def _running():
	try:
		with open("/var/run/nextwebif.pid") as f:
			os.kill(int(f.read().strip()), 0)
		return True
	except Exception:
		return False


def main(session, **kwargs):
	urls = "\n".join("http://%s:%d" % (ip, _port()) for ip in _ips())
	state = "läuft" if _running() else "ist gestoppt"
	text = "NextWebif %s.\n\nIm Browser öffnen:\n%s\n\nDienst jetzt neu starten?" % (state, urls)

	def cb(answer):
		if answer:
			os.system("%s restart >/dev/null 2>&1 &" % INIT)

	session.openWithCallback(cb, MessageBox, text, MessageBox.TYPE_YESNO, default=False)


def sessionstart(reason, session=None, **kwargs):
	# start the JSON bridge for the NextWebif server (Unix socket, root only)
	if reason == 0 and session is not None:
		try:
			from . import bridge
		except Exception:
			from Plugins.Extensions.NextWebif import bridge
		bridge.start(session)


def Plugins(**kwargs):
	return [PluginDescriptor(where=PluginDescriptor.WHERE_SESSIONSTART, fnc=sessionstart), PluginDescriptor(
		name="NextWebif",
		description="Modernes Webinterface – Adresse anzeigen & neu starten",
		where=[PluginDescriptor.WHERE_PLUGINMENU, PluginDescriptor.WHERE_EXTENSIONSMENU],
		icon="plugin.png",
		fnc=main,
	)]
