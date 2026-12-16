"""Minimal fake of enigma2's C++ module, shaped like the real API."""
import time

SERVICES = [
    ("1:0:19:283D:3FB:1:C00000:0:0:0:", "Das Erste HD"),
    ("1:64:1:0:0:0:0:0:0:0::Privat", "Privat"),
    ("1:0:19:2B66:3F9:1:C00000:0:0:0:", "ZDF HD"),
]
BOUQUETS = [('1:7:1:0:0:0:0:0:0:0:FROM BOUQUET "userbouquet.favourites.tv" ORDER BY bouquet', "Favoriten (TV)")]


class eServiceReference(object):
    isMarker = 64
    mustDescent = 1

    def __init__(self, s=""):
        self.s = s
        self.flags = self.mustDescent if s.endswith("/") and ":/" in s else 0

    def toString(self):
        return self.s

    def getPath(self):
        p = self.s.split(":", 10)
        return p[10] if len(p) > 10 and p[10].startswith("/") else ""

    def valid(self):
        return bool(self.s)

    def __eq__(self, o):
        return isinstance(o, eServiceReference) and o.s == self.s

    def __ne__(self, o):
        return not self.__eq__(o)


class _List(object):
    def __init__(self, items):
        self.items = list(items)

    def getContent(self, fields, sort):
        assert fields == "SN"
        return self.items

    def getNext(self):
        if not self.items:
            return eServiceReference()
        return self.items.pop(0)


class _Info(object):
    def getName(self, ref):
        return "Tatort"

    def getLength(self, ref):
        return 5300

    def getInfoString(self, ref, what):
        return {iServiceInformation.sDescription: "Krimi", iServiceInformation.sServiceref: SERVICES[0][0]}.get(what, "")

    def getInfo(self, ref, what):
        return 1765652400


class _Offline(object):
    def deleteFromDisk(self, simulate):
        return 0


class eServiceCenter(object):
    _i = None

    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i

    def list(self, ref):
        if "bouquets.tv" in ref.s or "bouquets.radio" in ref.s:
            return _List(BOUQUETS)
        if "userbouquet" in ref.s:
            return _List(SERVICES)
        if ref.s.startswith("2:0:1:"):
            return _List([eServiceReference("1:0:0:0:0:0:0:0:0:0:/media/hdd/movie/a.ts"), eServiceReference("2:0:1:0:0:0:0:0:0:0:/media/hdd/movie/Serien/")])
        return None

    def info(self, ref):
        return _Info()

    def offlineOperations(self, ref):
        return _Offline()


class _Event(object):
    def getEventId(self): return 4711
    def getEventName(self): return "Tagesschau"
    def getShortDescription(self): return "Nachrichten"
    def getExtendedDescription(self): return "Die Nachrichten des Tages"
    def getBeginTime(self): return int(time.time()) - 300
    def getDuration(self): return 900


class eEPGCache(object):
    PARTIAL_TITLE_SEARCH = 1
    NO_CASE_CHECK = 1
    _i = None

    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i

    def lookupEvent(self, query):
        fields = query[0]
        assert fields == "IBDTSERN", fields
        out = []
        now = int(time.time())
        for q in query[1:]:
            assert isinstance(q, tuple) and len(q) in (3, 4), q
            ref = q[0]
            out.append((4711, now - 300, 900, "Tagesschau", "Nachrichten", "", ref, "Das Erste HD"))
            if len(q) == 4:
                out.append((4712, now + 600, 5400, "Tatort", "Krimi", "", ref, "Das Erste HD"))
        return out

    def search(self, q):
        assert q[0] == "IBDTSERN" and len(q) == 5
        now = int(time.time())
        return [(9, now + 3600, 5400, "Tatort", "Krimi", "", SERVICES[0][0], "Das Erste HD")]

    def lookupEventId(self, ref, eid):
        return _Event()


class eDVBVolumecontrol(object):
    _i = None
    vol, muted = 40, False

    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i

    def getVolume(self): return self.vol
    def isMuted(self): return self.muted
    def setVolume(self, l, r): self.vol = l
    def volumeUp(self): self.vol += 5
    def volumeDown(self): self.vol -= 5
    def volumeToggleMute(self): self.muted = not self.muted


class eActionMap(object):
    _i = None
    log = []

    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i

    def keyPressed(self, dev, code, flag):
        assert isinstance(dev, str) and isinstance(code, int) and flag in (0, 1, 2, 3)
        self.log.append((code, flag))


class iFrontendInformation(object):
    signalQuality, signalPower, bitErrorRate, signalQualitydB = 1, 2, 3, 4


class iServiceInformation(object):
    sDescription, sServiceref, sTimeCreate = 1, 2, 3


class eDVBDB(object):
    _i = None
    reloaded = []

    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i

    def reloadServicelist(self): self.reloaded.append("l")
    def reloadBouquets(self): self.reloaded.append("b")


class eStreamServer(object):
    @classmethod
    def getInstance(cls):
        return cls()

    def getConnectedClients(self):
        return [("192.168.1.20", SERVICES[2][0], 0)]


class pNavigation(object):
    isRealRecording = 1
    isStreaming = 2
    isPseudoRecording = 4


class _Sig(object):
    def __init__(self): self.l = []
    def get(self): return self.l


class eDVBResourceManager(object):
    _i = None
    def __init__(self): self.frontendUseMaskChanged = _Sig()
    @classmethod
    def getInstance(cls):
        cls._i = cls._i or cls()
        return cls._i
