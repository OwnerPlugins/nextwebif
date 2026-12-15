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


def _ip():
	s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
	try:
		s.connect(("10.255.255.255", 1))  # no packet is sent
		return s.getsockname()[0]
	except Exception:
		return "IP-der-Box"
	finally:
		s.close()


def _running():
	try:
		with open("/var/run/nextwebif.pid") as f:
			os.kill(int(f.read().strip()), 0)
		return True
	except Exception:
		return False


def main(session, **kwargs):
	url = "http://%s:%d" % (_ip(), _port())
	state = "läuft" if _running() else "ist gestoppt"
	text = "NextWebif %s.\n\nIm Browser öffnen:\n%s\n\nDienst jetzt neu starten?" % (state, url)

	def cb(answer):
		if answer:
			os.system("%s restart >/dev/null 2>&1 &" % INIT)

	session.openWithCallback(cb, MessageBox, text, MessageBox.TYPE_YESNO, default=False)


def Plugins(**kwargs):
	return [PluginDescriptor(
		name="NextWebif",
		description="Modernes Webinterface – Adresse anzeigen & neu starten",
		where=[PluginDescriptor.WHERE_PLUGINMENU, PluginDescriptor.WHERE_EXTENSIONSMENU],
		fnc=main,
	)]
