from enigma import eServiceReference, SERVICES


class ServiceReference(object):
    def __init__(self, ref):
        self.ref = ref if isinstance(ref, eServiceReference) else eServiceReference(ref)

    def getServiceName(self):
        return dict(SERVICES).get(self.ref.toString(), "Unbekannt")
