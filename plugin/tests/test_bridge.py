"""Exercises every bridge endpoint against fake enigma2 modules.
Run: python3 plugin/tests/test_bridge.py"""
import os, sys, json, time
here = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(here, "stubs"))
sys.path.insert(0, os.path.join(here, "..", "NextWebif"))
import bridge
from Screens.InfoBar import InfoBar
bridge.set_session(InfoBar.instance.session)

BQ = '1:7:1:0:0:0:0:0:0:0:FROM BOUQUET "userbouquet.favourites.tv" ORDER BY bouquet'
REF = "1:0:19:283D:3FB:1:C00000:0:0:0:"
now = int(time.time())
calls = [
    ("GET", "/ping", {}), ("GET", "/status", {}), ("GET", "/info", {}), ("GET", "/tuners", {}), ("GET", "/signal", {}),
    ("GET", "/bouquets", {}), ("GET", "/bouquets", {"radio": "1"}), ("GET", "/services", {"ref": BQ}),
    ("GET", "/epg/now", {"bref": BQ}), ("GET", "/epg/next", {"bref": BQ}), ("GET", "/epg/service", {"ref": REF}),
    ("GET", "/epg/multi", {"bref": BQ, "from": str(now), "to": str(now + 7200)}), ("GET", "/epg/search", {"q": "tat"}),
    ("GET", "/timers", {}), ("GET", "/movies", {}), ("GET", "/settings", {}),
    ("POST", "/zap", {"ref": REF}), ("POST", "/zap", {"ref": "1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/a.ts"}),
    ("POST", "/key", {"code": 352, "long": True}), ("POST", "/volume", {"action": "set55"}), ("POST", "/volume", {"action": "up"}),
    ("POST", "/power", {"state": 0}), ("POST", "/power", {"state": 3}), ("POST", "/message", {"text": "Hallo", "type": 1, "timeout": 5}),
    ("POST", "/timers", {"serviceRef": REF, "eventId": 4711}),
    ("POST", "/timers", {"serviceRef": REF, "name": "Manuell", "begin": now + 100, "end": now + 3700, "justplay": True}),
    ("POST", "/timers/toggle", None), ("POST", "/timers/delete", None),
    ("POST", "/movies/delete", {"ref": "1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/a.ts"}),
    ("POST", "/settings", {"key": "config.usage.infobar_timeout", "value": "7"}),
    ("POST", "/settings", {"key": "config.usage.show_second_infobar", "value": "false"}),
    ("POST", "/settings", {"key": "config.av.videomode.HDMI", "value": "1080p"}),
    ("POST", "/settings", {"key": "config.Nims.0.configMode", "value": "advanced"}),
    ("POST", "/reload", {"mode": 2}),
]
bridge.start()
from enigma import eDVBResourceManager
for cb in eDVBResourceManager.getInstance().frontendUseMaskChanged.get():
    cb((1 << 8) | (1 << 9))
tn = bridge.tuners({})
assert tn[8]["live"] == "Das Erste HD" and tn[8]["rec"] == "ZDF HD", tn[8]
assert tn[9]["stream"] and not any(t["stream"] for i, t in enumerate(tn) if i != 9), tn
fails = 0
for m, p, arg in calls:
    if p in ("/timers/toggle", "/timers/delete"):
        t = bridge.timers({})[0]
        arg = {"ref": t["serviceRef"], "begin": t["begin"], "end": t["end"]}
    code, res = bridge.handle(m, p, arg if m == "GET" else {}, arg if m == "POST" else {})
    ok = res.get("ok")
    fails += 0 if ok else 1
    preview = json.dumps(res.get("data") if ok else res, ensure_ascii=False)[:110]
    print("%-4s %-14s %s %s" % (m, p, "OK " if ok else "ERR", preview))

# user errors must not be flagged internal
code, res = bridge.handle("POST", "/timers", {}, {"serviceRef": REF, "name": "conflict", "begin": now, "end": now + 60})
assert res["ok"] is False and not res.get("internal") and "Konflikt" in res["error"], res
code, res = bridge.handle("POST", "/settings", {}, {"key": "os.system", "value": "x"})
assert res["ok"] is False and not res.get("internal"), res
# checks on content
from Components.config import config
assert config.usage.infobar_timeout.value == 7 and config.usage.show_second_infobar.value is False
assert config.av.videomode["HDMI"].value == "1080p" and config.Nims[0].configMode.value == "advanced"
from enigma import eActionMap, eDVBVolumecontrol, eDVBDB
assert (352, 0) in eActionMap.log and (352, 3) in eActionMap.log and eActionMap.log[-1] == (352, 1)
assert eDVBDB.reloaded == ["b"], eDVBDB.reloaded
assert [i["ip"] for i in bridge.info({})["ifaces"]] == ["192.168.1.26", "10.5.0.2"]
print("\n%d Fehler" % fails)
sys.exit(1 if fails else 0)
