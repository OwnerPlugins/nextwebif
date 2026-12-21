class ConfigElement(object):
    def __init__(self, v): self.value = v; self.saved = None
    def save(self): self.saved = self.value


class ConfigBoolean(ConfigElement): pass
class ConfigYesNo(ConfigBoolean): pass
class ConfigInteger(ConfigElement): pass
class ConfigNumber(ConfigElement): pass
class ConfigSelection(ConfigElement): pass
class ConfigText(ConfigElement): pass


class ConfigSubsection(object):
    def dict(self):
        return dict((k, v) for k, v in self.__dict__.items())


class ConfigSubList(list): pass
class ConfigSubDict(dict): pass


class _CF(object):
    saved = 0
    def save(self): self.saved += 1


configfile = _CF()
config = ConfigSubsection()
config.usage = ConfigSubsection()
config.usage.infobar_timeout = ConfigInteger(5)
config.usage.show_second_infobar = ConfigYesNo(True)
config.usage.default_path = ConfigText("/media/hdd/movie/")
config.OpenWebif = ConfigSubsection()
config.OpenWebif.port = ConfigInteger(8088)
config.av = ConfigSubsection()
config.av.videomode = ConfigSubDict()
config.av.videomode["HDMI"] = ConfigSelection("2160p")
config.Nims = ConfigSubList()
n = ConfigSubsection(); n.configMode = ConfigSelection("simple"); config.Nims.append(n)
