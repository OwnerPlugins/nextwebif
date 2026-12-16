class _N(object):
    def getConfiguredAdapters(self): return ["eth0", "wg0"]
    def getAdapterAttribute(self, iface, a):
        return {"eth0": {"ip": [192, 168, 1, 26], "mac": "00:1d:ec:17:6f:62"}, "wg0": {"ip": [10, 5, 0, 2], "mac": ""}}[iface][a]


iNetwork = _N()
