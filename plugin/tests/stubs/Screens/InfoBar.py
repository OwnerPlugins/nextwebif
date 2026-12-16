class _Session(object):
    opened = []

    def open(self, screen, *a, **kw):
        self.opened.append((screen.__name__, a, kw))


class InfoBar(object):
    instance = None


class MoviePlayer(object):
    pass


InfoBar.instance = InfoBar()
InfoBar.instance.session = _Session()
InfoBar.instance.servicelist = None
