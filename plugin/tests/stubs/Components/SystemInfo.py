class BoxInfo(object):
    _d = {"displaybrand": "Vu+", "displaymodel": "Duo4K SE", "displaydistro": "openATV", "imageversion": "8.0", "transcoding": True}

    @classmethod
    def getItem(cls, k, default=None):
        return cls._d.get(k, default)
