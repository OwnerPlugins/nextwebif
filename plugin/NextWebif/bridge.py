# -*- coding: utf-8 -*-
"""
NextWebif bridge – runs inside enigma2 and exposes the receiver to the
NextWebif server through a small JSON API on a Unix socket
(/var/run/nextwebif-bridge.sock, root only).

All handlers run in enigma2's main (reactor) thread, so calling enigma2 APIs
is safe. Every handler is wrapped: an unexpected exception is reported as
{"ok": false, "internal": true}, and the Go side then falls back to OpenWebif
for that call – a bug here never takes the web interface down.

Written for Python 3 (OpenATV 7+); kept Python 2 compatible where cheap.
"""
from __future__ import absolute_import

import json
import os
import time
import traceback

from twisted.internet import reactor
from twisted.web import resource, server

SOCKET = "/var/run/nextwebif-bridge.sock"
VERSION = 1

_session = None


def set_session(session):
	global _session
	_session = session


class UserError(Exception):
	"""An error the user should see (e.g. timer conflict)."""


# --------------------------------------------------------------------------
# helpers
# --------------------------------------------------------------------------

def _s(v):
	if v is None:
		return ""
	if isinstance(v, bytes):
		return v.decode("utf-8", "replace")
	return str(v)


def _clean(name):
	# enigma2 uses \xc2\x86 / \xc2\x87 to mark emphasis in names
	return _s(name).replace("\xc2\x86", "").replace("\xc2\x87", "").replace("\u0086", "").replace("\u0087", "").strip()


def _nav():
	import NavigationInstance
	return NavigationInstance.instance


def _plain_ref(s):
	"""Stream relay services can play as 'ref + http%3a//127.0.0.1%3a17999/ref:name';
	report the original service reference instead."""
	if "%3a//" not in s:
		return s
	try:
		rest = s.split("%3a//", 1)[1]
		orig = rest.split("/", 1)[1].split(":")[0].replace("%3a", ":")
		return orig if orig.count(":") >= 10 else s
	except Exception:
		return s


def _service_name(ref):
	try:
		from ServiceReference import ServiceReference
		return _clean(ServiceReference(ref).getServiceName())
	except Exception:
		return ""


def _is_marker(ref):
	p = ref.split(":")
	return len(p) > 2 and p[1] in ("64", "320", "832")


def _event_dict(ev, ref="", name=""):
	return {
		"id": int(ev.getEventId() or 0),
		"serviceRef": ref,
		"serviceName": name,
		"title": _clean(ev.getEventName()),
		"short": _clean(ev.getShortDescription()),
		"long": _clean(ev.getExtendedDescription()),
		"begin": int(ev.getBeginTime() or 0),
		"duration": int(ev.getDuration() or 0),
	}


def _epg_rows(rows):
	# lookupEvent / search with fields "IBDTSERN"
	out = []
	for r in rows or []:
		if not r or r[0] is None or r[1] is None:
			continue
		out.append({
			"id": int(r[0] or 0), "begin": int(r[1] or 0), "duration": int(r[2] or 0),
			"title": _clean(r[3]), "short": _clean(r[4]), "long": _clean(r[5]),
			"serviceRef": _s(r[6]), "serviceName": _clean(r[7]),
		})
	return out


def _epgcache():
	from enigma import eEPGCache
	return eEPGCache.getInstance()


def _list(ref, fields="SN"):
	from enigma import eServiceCenter, eServiceReference
	lst = eServiceCenter.getInstance().list(eServiceReference(ref))
	return (lst and lst.getContent(fields, True)) or []


def _bouquet_root(radio):
	t = 2 if radio else 1
	return '1:7:%d:0:0:0:0:0:0:0:FROM BOUQUET "bouquets.%s" ORDER BY bouquet' % (t, "radio" if radio else "tv")


def _bool(v):
	return v in (True, 1, "1", "true", "True", "yes", "on")


# --------------------------------------------------------------------------
# status, info, tuners, signal
# --------------------------------------------------------------------------

def status(q):
	import Screens.Standby
	from enigma import eDVBVolumecontrol
	nav = _nav()
	vc = eDVBVolumecontrol.getInstance()
	ref = nav.getCurrentlyPlayingServiceReference()
	st = {
		"serviceRef": _plain_ref(ref.toString()) if ref else "",
		"serviceName": _service_name(ref) if ref else "",
		"volume": int(vc.getVolume()),
		"muted": bool(vc.isMuted()),
		"standby": Screens.Standby.inStandby is not None,
		"recording": False,
	}
	try:
		# streams are recordable services too – count real timer recordings only
		st["recording"] = any(t.state == 2 and not t.justplay for t in nav.RecordTimer.timer_list)
	except Exception:
		pass
	svc = nav.getCurrentService()
	if svc and ref:
		info = svc.info()
		ev = info and info.getEvent(0)
		if ev:
			st["event"] = _event_dict(ev, st["serviceRef"], st["serviceName"])
	return st


def _read(path):
	try:
		with open(path) as f:
			return f.read().strip()
	except Exception:
		return ""


def _boxinfo(key, default=""):
	try:
		from Components.SystemInfo import BoxInfo
		v = BoxInfo.getItem(key)
		if v not in (None, ""):
			return _s(v)
	except Exception:
		pass
	return default


def _uptime():
	try:
		secs = int(float(_read("/proc/uptime").split()[0]))
	except Exception:
		return ""
	d, rem = divmod(secs, 86400)
	h, rem = divmod(rem, 3600)
	m = rem // 60
	return ("%dd %dh %dm" % (d, h, m)) if d else ("%dh %dm" % (h, m))


def _human(n):
	for u in ("B", "KB", "MB", "GB", "TB"):
		if n < 1000:
			return "%.1f %s" % (n, u) if u != "B" else "%d B" % n
		n /= 1000.0
	return "%.1f PB" % n


def _disks():
	out = []
	seen = set()
	for line in _read("/proc/mounts").splitlines():
		p = line.split()
		if len(p) < 3 or not p[1].startswith("/media/") or p[1] in seen:
			continue
		if p[2] in ("autofs", "tmpfs", "nfs", "cifs", "smb3"):
			continue
		seen.add(p[1])
		try:
			st = os.statvfs(p[1])
		except Exception:
			continue
		cap = st.f_blocks * st.f_frsize
		if cap < 64 * 1024 * 1024:
			continue
		out.append({"model": p[0].split("/")[-1], "mount": p[1], "capacity": _human(cap), "free": _human(st.f_bavail * st.f_frsize)})
	return out


def _ifaces():
	out = []
	try:
		from Components.Network import iNetwork
		for iface in iNetwork.getConfiguredAdapters():
			ip = iNetwork.getAdapterAttribute(iface, "ip")
			mac = iNetwork.getAdapterAttribute(iface, "mac") or ""
			if ip and ip != [0, 0, 0, 0]:
				out.append({"name": iface, "ip": "%d.%d.%d.%d" % tuple(ip), "mac": _s(mac)})
	except Exception:
		pass
	return out


def _nim_slots():
	from Components.NimManager import nimmanager
	return [s for s in nimmanager.nim_slots if s.type is not None or getattr(s, "isFBCLink", lambda: False)()]


def _tuner_number(feinfo):
	try:
		return int(feinfo.getAll(True).get("tuner_number", -1))
	except Exception:
		try:
			return int(feinfo.getFrontendData().get("tuner_number", -1))
		except Exception:
			return -1


def tuners(q=None):
	from Components.NimManager import nimmanager
	out = []
	for slot in nimmanager.nim_slots:
		try:
			desc = slot.getFullDescription()
		except Exception:
			desc = _s(getattr(slot, "description", ""))
		out.append({"name": _s(slot.getSlotName()), "type": _clean(desc), "live": "", "rec": "", "stream": ""})
	nav = _nav()
	# live picture
	svc = nav.getCurrentService()
	if svc:
		fe = svc.frontendInfo()
		n = _tuner_number(fe) if fe else -1
		if 0 <= n < len(out):
			out[n]["live"] = _service_name(nav.getCurrentlyPlayingServiceReference())
	# running recordings (timers) per tuner
	timer_recs = {}
	try:
		for t in nav.RecordTimer.timer_list:
			rs = getattr(t, "record_service", None)
			if t.state == 2 and rs and not t.justplay:
				fe = rs.frontendInfo()
				n = _tuner_number(fe) if fe else -1
				if 0 <= n < len(out):
					name = _clean(t.service_ref.getServiceName())
					out[n]["rec"] = (out[n]["rec"] + ", " + name) if out[n]["rec"] else name
					timer_recs[n] = timer_recs.get(n, 0) + 1
	except Exception:
		pass
	# streams (browser, VLC, other boxes): enigma2 runs every stream client as
	# a recordable service. Everything in getRecordings() that is not a timer
	# recording is a stream – the same way OpenWebif counts them.
	try:
		names = []
		try:
			from enigma import eStreamServer
			for c in eStreamServer.getInstance().getConnectedClients() or []:
				name = _service_name(_s(c[1])) if len(c) > 1 and c[1] else ""
				if name and name not in names:
					names.append(name)
		except Exception:
			pass
		label = ", ".join(names) or "Stream"
		for rs in nav.getRecordings() or []:
			fe = rs.frontendInfo() if hasattr(rs, "frontendInfo") else None
			n = _tuner_number(fe) if fe else -1
			if not 0 <= n < len(out):
				continue
			if timer_recs.get(n, 0) > 0:
				timer_recs[n] -= 1
				continue
			out[n]["stream"] = label
		# images that keep streams out of getRecordings(): every tuner in use
		# that is neither the live picture nor a recording carries a stream
		mask = tuner_use_mask()
		if names and mask:
			for n in range(len(out)):
				if mask >> n & 1 and not (out[n]["live"] or out[n]["rec"] or out[n]["stream"]):
					out[n]["stream"] = label
	except Exception:
		pass
	return out


def info(q):
	brand = _boxinfo("displaybrand") or _read("/proc/stb/info/brand") or "enigma2"
	model = _boxinfo("displaymodel") or _read("/proc/stb/info/vumodel") or _read("/proc/stb/info/model")
	distro = _boxinfo("displaydistro") or _boxinfo("distro")
	imagever = _boxinfo("imageversion") or _boxinfo("imgversion")
	return {
		"brand": brand, "model": model,
		"chipset": _boxinfo("socfamily") or _read("/proc/stb/info/chipset"),
		"image": ("%s %s" % (distro, imagever)).strip(),
		"enigma": _boxinfo("compiledate") or _read("/etc/version")[:8],
		"kernel": os.uname()[2], "webif": "NextWebif bridge %d" % VERSION, "uptime": _uptime(),
		"tuners": tuners(), "disks": _disks(), "ifaces": _ifaces(),
		"transcoding": bool(_boxinfo("transcoding") or os.path.exists("/proc/stb/encoder/0") or os.path.exists("/dev/bcm_enc0")),
	}


def signal(q):
	from enigma import iFrontendInformation
	svc = _nav().getCurrentService()
	fe = svc and svc.frontendInfo()
	if not fe:
		return {"snr": 0, "db": "", "agc": 0, "ber": 0}
	snr = fe.getFrontendInfo(iFrontendInformation.signalQuality)
	agc = fe.getFrontendInfo(iFrontendInformation.signalPower)
	ber = fe.getFrontendInfo(iFrontendInformation.bitErrorRate)
	db = fe.getFrontendInfo(iFrontendInformation.signalQualitydB)
	return {
		"snr": int(snr * 100 / 65536) if snr > 0 else 0,
		"agc": int(agc * 100 / 65536) if agc > 0 else 0,
		"ber": int(ber) if ber > 0 else 0,
		"db": ("%.2f dB" % (db / 100.0)) if db and db > 0 and db != 0x12345678 else "",
	}


# --------------------------------------------------------------------------
# service lists
# --------------------------------------------------------------------------

def bouquets(q):
	radio = _bool(q.get("radio"))
	return [{"ref": _s(r), "name": _clean(n)} for (r, n) in _list(_bouquet_root(radio))]


def services(q):
	out = []
	n = 0
	for (r, name) in _list(q["ref"]):
		r = _s(r)
		m = _is_marker(r)
		if not m:
			n += 1
		out.append({"ref": r, "name": _clean(name), "number": 0 if m else n, "marker": m})
	return out


# --------------------------------------------------------------------------
# control
# --------------------------------------------------------------------------

def _infobar():
	from Screens.InfoBar import InfoBar
	return InfoBar.instance


def zap(body):
	from enigma import eServiceReference
	ref = eServiceReference(_s(body["ref"]))
	ib = _infobar()
	path = ref.getPath()
	if path:  # recording → movie player
		from Screens.InfoBar import MoviePlayer
		(ib.session if ib else _session).open(MoviePlayer, ref)
		return True
	bq = body.get("bouquet")
	if bq and ib and getattr(ib, "servicelist", None):
		# keep the channel list in sync: open the bouquet that contains the service
		sl = ib.servicelist
		try:
			broot = eServiceReference(_s(bq))
			if sl.getRoot() != broot:
				sl.clearPath()
				if sl.bouquet_root != broot:
					sl.enterPath(sl.bouquet_root)
				sl.enterPath(broot)
			sl.setCurrentSelection(ref)
			if sl.getCurrentSelection() == ref:
				sl.zap()
				return True
		except Exception:
			pass
	_nav().playService(ref)
	return True


def key(body):
	from enigma import eActionMap
	code = int(body["code"])
	amap = eActionMap.getInstance()
	dev = "dreambox advanced remote control (native)"
	amap.keyPressed(dev, code, 0)  # make
	if _bool(body.get("long")):
		amap.keyPressed(dev, code, 3)  # long
	amap.keyPressed(dev, code, 1)  # break
	return True


def volume(body):
	from enigma import eDVBVolumecontrol
	vc = eDVBVolumecontrol.getInstance()
	a = _s(body.get("action"))
	try:
		from Components.VolumeControl import VolumeControl
		ctl = VolumeControl.instance
	except Exception:
		ctl = None
	if a == "up":
		ctl.volUp() if ctl else vc.volumeUp()
	elif a == "down":
		ctl.volDown() if ctl else vc.volumeDown()
	elif a == "mute":
		ctl.volMute() if ctl else vc.volumeToggleMute()
	elif a.startswith("set"):
		v = max(0, min(100, int(a[3:] or 0)))
		vc.setVolume(v, v)
		if ctl:
			try:
				ctl.volSave()
			except Exception:
				pass
	else:
		raise UserError("unbekannte Aktion")
	return True


def power(body):
	import Screens.Standby
	from Screens.Standby import Standby, TryQuitMainloop
	state = int(body["state"])
	session = _session or (_infobar() and _infobar().session)
	standby = Screens.Standby.inStandby
	if state == 0:  # toggle
		if standby:
			standby.Power()
		else:
			session.open(Standby)
	elif state == 4:  # wakeup
		if standby:
			standby.Power()
	elif state == 5:  # standby
		if not standby:
			session.open(Standby)
	elif state in (1, 2, 3):  # deep standby, reboot, restart GUI
		if standby:
			standby.Power()
		session.open(TryQuitMainloop, state)
	else:
		raise UserError("unbekannter Zustand")
	return True


def message(body):
	from Screens.MessageBox import MessageBox
	t = int(body.get("type", 1))
	types = {0: MessageBox.TYPE_YESNO, 1: MessageBox.TYPE_INFO, 2: MessageBox.TYPE_WARNING, 3: MessageBox.TYPE_ERROR}
	_session.open(MessageBox, _s(body["text"]), type=types.get(t, MessageBox.TYPE_INFO), timeout=int(body.get("timeout", 10)))
	return True


# --------------------------------------------------------------------------
# EPG
# --------------------------------------------------------------------------

def _bouquet_refs(bref):
	return [_s(r) for (r, n) in _list(bref) if not _is_marker(_s(r))]


def epg_now(q, which=0):
	refs = _bouquet_refs(q["bref"])
	return _epg_rows(_epgcache().lookupEvent(["IBDTSERN"] + [(r, which, -1) for r in refs]))


def epg_next(q):
	return epg_now(q, 1)


def epg_service(q):
	return _epg_rows(_epgcache().lookupEvent(["IBDTSERN", (_s(q["ref"]), 0, -1, -1)]))


def epg_multi(q):
	start = int(q.get("from") or time.time())
	end = int(q.get("to") or start + 6 * 3600)
	minutes = max(1, (end - start) // 60)
	refs = _bouquet_refs(q["bref"])
	return _epg_rows(_epgcache().lookupEvent(["IBDTSERN"] + [(r, 0, start, minutes) for r in refs]))


def epg_search(q):
	from enigma import eEPGCache
	query = _s(q.get("q")).strip()
	if not query:
		return []
	rows = _epgcache().search(("IBDTSERN", 500, eEPGCache.PARTIAL_TITLE_SEARCH, query, eEPGCache.NO_CASE_CHECK))
	now = time.time()
	return sorted([e for e in _epg_rows(rows) if e["begin"] + e["duration"] > now], key=lambda e: e["begin"])


# --------------------------------------------------------------------------
# timers
# --------------------------------------------------------------------------

def _timer_dict(t):
	return {
		"serviceRef": t.service_ref.ref.toString(),
		"serviceName": _clean(t.service_ref.getServiceName()),
		"name": _clean(t.name), "description": _clean(t.description),
		"begin": int(t.begin), "end": int(t.end), "state": int(t.state),
		"disabled": bool(t.disabled), "repeated": int(t.repeated or 0),
		"eventId": int(t.eit or 0), "justplay": bool(t.justplay),
	}


def timers(q):
	rt = _nav().RecordTimer
	return [_timer_dict(t) for t in list(rt.timer_list) + list(rt.processed_timers)]


def _find_timer(body):
	rt = _nav().RecordTimer
	ref, begin, end = _s(body["ref"]), int(body["begin"]), int(body["end"])
	for t in list(rt.timer_list) + list(rt.processed_timers):
		if t.service_ref.ref.toString() == ref and int(t.begin) == begin and int(t.end) == end:
			return t
	raise UserError("Timer nicht gefunden")


def timer_add(body):
	from enigma import eServiceReference
	from RecordTimer import RecordTimerEntry, parseEvent
	from ServiceReference import ServiceReference
	ref = _s(body["serviceRef"])
	eid = int(body.get("eventId") or 0)
	justplay = _bool(body.get("justplay"))
	if eid and not body.get("begin"):
		ev = _epgcache().lookupEventId(eServiceReference(ref), eid)
		if not ev:
			raise UserError("Sendung nicht im EPG gefunden")
		begin, end, name, description, eit = parseEvent(ev)
	else:
		begin, end = int(body["begin"]), int(body["end"])
		name, description, eit = _s(body.get("name")), _s(body.get("description")), eid or None
	if end <= begin:
		raise UserError("Ende muss nach dem Beginn liegen")
	t = RecordTimerEntry(ServiceReference(ref), begin, end, name, description, eit, False, justplay)
	t.repeated = int(body.get("repeated") or 0)
	conflicts = _nav().RecordTimer.record(t)
	if conflicts:
		names = ", ".join(_clean(c.name) for c in conflicts[:3])
		raise UserError("Timer-Konflikt mit: " + names)
	return True


def timer_delete(body):
	rt = _nav().RecordTimer
	rt.removeEntry(_find_timer(body))
	return True


def timer_toggle(body):
	rt = _nav().RecordTimer
	t = _find_timer(body)
	if t.disabled:
		t.enable()
	else:
		t.disable()
	rt.timeChanged(t)
	try:
		rt.saveTimer()
	except Exception:
		pass
	return True


# --------------------------------------------------------------------------
# recordings
# --------------------------------------------------------------------------

def movies(q):
	from enigma import eServiceCenter, eServiceReference, iServiceInformation
	try:
		from Components.config import config
		default = config.usage.default_path.value
	except Exception:
		default = "/media/hdd/movie/"
	d = _s(q.get("dir")) or default
	if not d.endswith("/"):
		d += "/"
	sc = eServiceCenter.getInstance()
	lst = sc.list(eServiceReference("2:0:1:0:0:0:0:0:0:0:" + d))
	out = {"directory": d, "folders": [], "movies": []}
	if not lst:
		return out
	while True:
		ref = lst.getNext()
		if not ref.valid():
			break
		path = ref.getPath()
		if ref.flags & eServiceReference.mustDescent:
			name = os.path.basename(path.rstrip("/"))
			if name and name not in ("..", ".Trash", "trashcan"):
				out["folders"].append(path)
			continue
		inf = sc.info(ref)
		if not inf:
			continue
		length = inf.getLength(ref)
		try:
			size = os.stat(path).st_size
		except Exception:
			size = 0
		out["movies"].append({
			"ref": ref.toString(), "filename": path, "title": _clean(inf.getName(ref)),
			"description": _clean(inf.getInfoString(ref, iServiceInformation.sDescription)),
			"service": _service_name(inf.getInfoString(ref, iServiceInformation.sServiceref)),
			"begin": int(inf.getInfo(ref, iServiceInformation.sTimeCreate) or 0),
			"length": ("%d:%02d" % (length // 60, length % 60)) if length and length > 0 else "",
			"size": size,
		})
	return out


def movie_delete(body):
	from enigma import eServiceCenter, eServiceReference
	ref = eServiceReference(_s(body["ref"]))
	off = eServiceCenter.getInstance().offlineOperations(ref)
	if not off or off.deleteFromDisk(0):
		raise UserError("Aufnahme konnte nicht gelöscht werden")
	return True


# --------------------------------------------------------------------------
# settings (config.*)
# --------------------------------------------------------------------------

def _walk(node, path, out):
	from Components.config import ConfigSubsection, ConfigSubList, ConfigSubDict, ConfigElement
	if isinstance(node, ConfigElement):
		try:
			v = node.value
			if isinstance(v, bool):
				v = "true" if v else "false"
			elif isinstance(v, (list, tuple)):
				v = ",".join(_s(x) for x in v)
			out.append({"key": path, "value": _s(v)})
		except Exception:
			pass
	elif isinstance(node, ConfigSubsection):
		for k, child in sorted(node.dict().items()):
			_walk(child, path + "." + k, out)
	elif isinstance(node, ConfigSubList):
		for i, child in enumerate(node):
			_walk(child, "%s.%d" % (path, i), out)
	elif isinstance(node, ConfigSubDict):
		for k, child in node.items():
			_walk(child, "%s.%s" % (path, k), out)


def settings(q):
	from Components.config import config
	out = []
	_walk(config, "config", out)
	return out


def _resolve(key):
	from Components.config import config
	parts = key.split(".")
	if not parts or parts[0] != "config":
		raise UserError("Schlüssel muss mit config. beginnen")
	node = config
	for p in parts[1:]:
		if p.isdigit():
			node = node[int(p)]
		else:
			try:
				node = getattr(node, p)
			except Exception:
				node = node[p]
	return node


def set_setting(body):
	from Components.config import ConfigBoolean, ConfigInteger, ConfigNumber, ConfigElement, configfile
	key, value = _s(body["key"]), _s(body["value"])
	el = _resolve(key)
	if not isinstance(el, ConfigElement):
		raise UserError("keine einzelne Einstellung")
	if isinstance(el, ConfigBoolean):
		el.value = value.lower() in ("true", "1", "yes", "on")
	elif isinstance(el, (ConfigInteger, ConfigNumber)):
		el.value = int(value)
	else:
		el.value = value
	el.save()
	configfile.save()
	return True


def reload_services(body):
	from enigma import eDVBDB
	db = eDVBDB.getInstance()
	mode = int(body.get("mode", 0))
	if mode in (0, 1):
		db.reloadServicelist()
	if mode in (0, 2):
		db.reloadBouquets()
	try:
		ib = _infobar()
		if ib and ib.servicelist:
			ib.servicelist.reloadBouquets() if hasattr(ib.servicelist, "reloadBouquets") else None
	except Exception:
		pass
	return True


def ping(q):
	return {"bridge": VERSION}


# --------------------------------------------------------------------------
# HTTP plumbing
# --------------------------------------------------------------------------

def debug_tuners(q):
	"""Raw view of everything that tells which tuner is in use – for bug reports."""
	import traceback
	nav = _nav()
	out = {}

	def attempt(key, fn):
		try:
			out[key] = fn()
		except Exception:
			out[key] = "ERROR " + traceback.format_exc().strip().splitlines()[-1]

	def fe_dump(svc):
		fe = svc.frontendInfo() if svc is not None and hasattr(svc, "frontendInfo") else None
		if not fe:
			return None
		d = {}
		for k, f in (("all", lambda: fe.getAll(True)), ("data", lambda: fe.getFrontendData())):
			try:
				v = f()
				d[k] = dict((str(a), _s(b) if isinstance(b, (bytes, str)) else b) for a, b in (v or {}).items() if isinstance(b, (int, str, bytes, float)))
			except Exception as e:
				d[k] = "ERROR %s" % e
		return d

	def recs(*args):
		r = nav.getRecordings(*args) or []
		return [{"repr": repr(x)[:80], "fe": fe_dump(x)} for x in r]

	attempt("getRecordings()", lambda: recs())
	attempt("getRecordings(False)", lambda: recs(False))
	attempt("pNavigation", lambda: dict((k, getattr(__import__("enigma").pNavigation, k)) for k in dir(__import__("enigma").pNavigation) if k.startswith("is")))
	attempt("getRecordings(False, any)", lambda: recs(False, getattr(__import__("enigma").pNavigation, "isAnyRecording", 0xffff)))
	attempt("streamClients", lambda: [[_s(y) if isinstance(y, (str, bytes)) else y for y in c] for c in (__import__("enigma").eStreamServer.getInstance().getConnectedClients() or [])])
	attempt("currentService", lambda: fe_dump(nav.getCurrentService()))
	attempt("recordTimers", lambda: [[t.state, bool(t.justplay), repr(getattr(t, "record_service", None))[:60]] for t in nav.RecordTimer.timer_list if t.state == 2])
	attempt("useMask", lambda: tuner_use_mask())
	attempt("activeStreamings", lambda: repr(getattr(nav, "activeStreamings", None))[:300])
	attempt("navMethods", lambda: [m for m in dir(nav) if "ecord" in m or "tream" in m])
	return out


GET = {
	"/debug/tuners": debug_tuners,
	"/ping": ping, "/status": status, "/info": info, "/tuners": tuners, "/signal": signal,
	"/bouquets": bouquets, "/services": services,
	"/epg/now": epg_now, "/epg/next": epg_next, "/epg/service": epg_service,
	"/epg/multi": epg_multi, "/epg/search": epg_search,
	"/timers": timers, "/movies": movies, "/settings": settings,
}
POST = {
	"/zap": zap, "/key": key, "/volume": volume, "/power": power, "/message": message,
	"/timers": timer_add, "/timers/delete": timer_delete, "/timers/toggle": timer_toggle,
	"/movies/delete": movie_delete, "/settings": set_setting, "/reload": reload_services,
}


def handle(method, path, query, body):
	"""Dispatch one request. Returns (http_status, dict). Used by the HTTP
	resource and directly by the tests."""
	table = GET if method == "GET" else POST
	fn = table.get(path)
	if fn is None:
		return 404, {"ok": False, "error": "unknown endpoint " + path}
	try:
		arg = query if method == "GET" else body
		return 200, {"ok": True, "data": fn(arg)}
	except UserError as e:
		return 200, {"ok": False, "error": _s(e)}
	except Exception as e:
		traceback.print_exc()
		return 200, {"ok": False, "internal": True, "error": "%s: %s" % (type(e).__name__, _s(e))}


class Bridge(resource.Resource):
	isLeaf = True

	def render(self, request):
		method = _s(request.method)
		path = _s(request.path)
		query = dict((_s(k), _s(v[0])) for k, v in (request.args or {}).items())
		body = {}
		if method == "POST":
			raw = request.content.read()
			if raw:
				body = json.loads(_s(raw))
		code, res = handle(method, path, query, body)
		request.setResponseCode(code)
		request.setHeader(b"content-type", b"application/json; charset=utf-8")
		return json.dumps(res).encode("utf-8")


_port = None


# enigma2 reports which frontends are in use as a bit mask (the same signal
# drives the A/B/C… tuner letters in the infobar). Streams are not listed in
# getRecordings() on every image, but they always show up here.
_use_mask = None


def _mask_changed(mask):
	global _use_mask
	_use_mask = int(mask)


def _watch_tuners():
	try:
		from enigma import eDVBResourceManager
		rm = eDVBResourceManager.getInstance()
		if rm and _mask_changed not in rm.frontendUseMaskChanged.get():
			rm.frontendUseMaskChanged.get().append(_mask_changed)
	except Exception as e:
		print("[NextWebif] tuner mask unavailable: %s" % e)


def tuner_use_mask():
	if _use_mask is not None:
		return _use_mask
	# not changed since we started: ask the infobar's TunerInfo source
	try:
		from Screens.InfoBar import InfoBar
		ib = InfoBar.instance
		src = ib and ib.get("TunerInfo") if hasattr(ib, "get") else None
		m = getattr(src, "tuner_use_mask", None)
		if m is not None:
			return int(m)
	except Exception:
		pass
	return None


def start(session=None):
	global _port
	_watch_tuners()
	if session is not None:
		set_session(session)
	if _port is not None:
		return
	try:
		if os.path.exists(SOCKET):
			os.remove(SOCKET)
		_port = reactor.listenUNIX(SOCKET, server.Site(Bridge()), mode=0o600)
		print("[NextWebif] bridge listening on %s" % SOCKET)
	except Exception as e:
		print("[NextWebif] bridge could not start: %s" % e)


def stop():
	global _port
	if _port is not None:
		_port.stopListening()
		_port = None
