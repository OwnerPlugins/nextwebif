class _Slot(object):
    def __init__(self, i, t):
        self.slot, self.type = i, t

    def getSlotName(self):
        return "Tuner " + chr(65 + self.slot)

    def getFullDescription(self):
        return "Vuplus DVB-S NIM(45308X FBC) (DVB-S2X)" if self.slot >= 8 else "Vuplus DVB-C NIM(BCM3158) (DVB-C)"


class _NM(object):
    nim_slots = [_Slot(i, "DVB-S2X" if i >= 8 else "DVB-C") for i in range(16)]


nimmanager = _NM()
