class RecordTimerEntry(object):
    def __init__(self, serviceref, begin, end, name, description, eit, disabled=False, justplay=False, *a, **kw):
        self.service_ref, self.begin, self.end, self.name, self.description = serviceref, begin, end, name, description
        self.eit, self.disabled, self.justplay, self.repeated, self.state = eit, disabled, justplay, 0, 0


def parseEvent(ev, description=True):
    b = ev.getBeginTime()
    return (b - 180, b + ev.getDuration() + 600, ev.getEventName(), ev.getShortDescription(), ev.getEventId())
