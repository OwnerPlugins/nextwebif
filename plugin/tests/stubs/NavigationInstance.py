from enigma import eServiceReference, SERVICES


class _FE(object):
    def __init__(self, n): self.n = n
    def getAll(self, b): return {"tuner_number": self.n}
    def getFrontendInfo(self, what): return {1: 58000, 2: 60000, 3: 0, 4: 1340}[what]


class _Info(object):
    def getEvent(self, n):
        from enigma import _Event
        return _Event()


class _Svc(object):
    def info(self): return _Info()
    def frontendInfo(self): return _FE(8)


class _Rec(object):
    def __init__(self, n): self.n = n
    def frontendInfo(self): return _FE(self.n)


class _SR(object):
    def __init__(self, ref): self.ref = eServiceReference(ref)
    def getServiceName(self): return "ZDF HD"


class _Timer(object):
    def __init__(self):
        import time
        self.service_ref = _SR(SERVICES[2][0])
        self.name, self.description = "Terra X", "Doku"
        self.begin, self.end = int(time.time()) - 60, int(time.time()) + 3600
        self.state, self.disabled, self.repeated, self.eit, self.justplay = 2, False, 0, 9, False
        self.record_service = _Svc()

    def enable(self): self.disabled = False
    def disable(self): self.disabled = True


class _RT(object):
    def __init__(self):
        self.timer_list = [_Timer()]
        self.processed_timers = []

    def record(self, t):
        if t.name == "conflict":
            return [self.timer_list[0]]
        self.timer_list.append(t)
        return None

    def removeEntry(self, t): self.timer_list.remove(t)
    def timeChanged(self, t): pass
    def saveTimer(self): pass


class _Nav(object):
    def __init__(self):
        self.cur = eServiceReference(SERVICES[0][0])
        self.RecordTimer = _RT()

    def getCurrentlyPlayingServiceReference(self): return self.cur
    def getCurrentService(self): return _Svc()
    def getRecordings(self, simulate=False, kind=None):
        # one timer recording on tuner I (8); streams are not listed here
        # (like OpenATV 8), they only show up in the tuner use mask
        return [_Rec(8)]
    def playService(self, ref): self.cur = ref


instance = _Nav()
