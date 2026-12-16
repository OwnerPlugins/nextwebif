package enigma

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Responses shaped like a real OpenWebif (OpenATV) box.
var fixtures = map[string]string{
	"/api/statusinfo": `{"volume": 35, "muted": false, "transcoding": true, "currservice_filename": "", "currservice_id": 4711,
		"currservice_name": "Tagesschau", "currservice_serviceref": "1:0:19:283D:3FB:1:C00000:0:0:0:", "currservice_begin": "20:00",
		"currservice_begin_timestamp": 1765652400, "currservice_end": "20:15", "currservice_end_timestamp": 1765653300,
		"currservice_description": "Nachrichten", "currservice_station": "Das Erste HD", "currservice_fulldescription": "Die Nachrichten",
		"inStandby": "false", "isRecording": "true", "Recording_list": "\n"}`,
	"/api/getservices": `{"result": true, "pos": 0, "services": [
		{"servicereference": "1:64:1:0:0:0:0:0:0:0::ARD", "servicename": "ARD", "pos": 0},
		{"servicereference": "1:0:19:283D:3FB:1:C00000:0:0:0:", "servicename": "Das Erste HD", "pos": 1}]}`,
	"/api/epgnow": `{"result": true, "events": [{"id": 4711, "sref": "1:0:19:283D:3FB:1:C00000:0:0:0:", "sname": "Das Erste HD",
		"title": "Tagesschau", "shortdesc": "Nachrichten", "longdesc": "", "begin_timestamp": 1765652400, "duration_sec": 900, "now_timestamp": 1765652500}]}`,
	"/api/timerlist": `{"result": true, "timers": [{"serviceref": "1:0:19:283D:3FB:1:C00000:0:0:0:", "servicename": "Das Erste HD",
		"name": "Tatort", "description": "Krimi", "begin": 1765652400, "end": 1765658000, "state": 0, "disabled": 0, "repeated": 0, "eit": 99, "justplay": 0}]}`,
	"/api/about": `{"info": {"brand": "Vu+", "model": "Duo 4K SE", "chipset": "BCM7444S", "imagever": "7.6", "friendlyimagedistro": "openATV",
		"enigmaver": "2025-06-01", "kernelver": "4.1.20", "webifver": "OWIF 2.2", "uptime": "1d 2:03",
		"tuners": [{"name": "Tuner A", "type": "DVB-S2X FBC", "live": "Das Erste HD", "rec": "", "stream": ""}, {"name": "Tuner B", "type": "DVB-C", "live": "", "rec": ["ZDF HD", "ZDFneo HD"], "stream": "N/A"}], "hdd": [{"model": "WD", "mount": "/media/hdd", "capacity": "1.8 TB", "free": "1.2 TB"}],
		"ifaces": [{"name": "eth0", "ip": "192.168.1.40", "mac": "00:1d"}]}}`,
	"/api/settings":          `{"result": true, "settings": [["config.usage.infobar_timeout", "5"], ["config.av.videomode.HDMI", "2160p"]]}`,
	"/api/signal":            `{"snr": 87, "db": "13.40 dB", "agc": 95, "ber": 0}`,
	"/api/zap":               `{"result": true, "message": "Active service is now 'Das Erste HD'"}`,
	"/api/timeraddbyeventid": `{"result": false, "message": "Conflicting Timer(s) detected! Tatort"}`,
}

func TestOpenWebifParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f, ok := fixtures[r.URL.Path]; ok {
			w.Write([]byte(f))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	o, _ := NewOpenWebif(srv.URL, "", "")
	ctx := context.Background()

	st, err := o.Status(ctx)
	if err != nil || st.ServiceName != "Das Erste HD" || !st.Recording || st.Standby || st.Event == nil || st.Event.Duration != 900 {
		t.Errorf("status: %v %+v", err, st)
	}
	svc, err := o.Services(ctx, "x")
	if err != nil || len(svc) != 2 || !svc[0].Marker || svc[1].Number != 1 {
		t.Errorf("services: %v %+v", err, svc)
	}
	ev, err := o.EPGNow(ctx, "x")
	if err != nil || len(ev) != 1 || ev[0].ID != 4711 {
		t.Errorf("epg: %v %+v", err, ev)
	}
	tm, err := o.Timers(ctx)
	if err != nil || len(tm) != 1 || tm[0].EventID != 99 || tm[0].Disabled {
		t.Errorf("timers: %v %+v", err, tm)
	}
	info, err := o.Info(ctx)
	if err != nil || info.Model != "Duo 4K SE" || info.Image != "openATV 7.6" || len(info.Tuners) != 2 || info.Tuners[0].Live != "Das Erste HD" || info.Tuners[1].Rec != "ZDF HD, ZDFneo HD" || info.Tuners[1].Stream != "" {
		t.Errorf("info: %v %+v", err, info)
	}
	set, err := o.Settings(ctx)
	if err != nil || len(set) != 2 {
		t.Errorf("settings: %v %+v", err, set)
	}
	if err := o.Zap(ctx, "x"); err != nil {
		t.Errorf("zap: %v", err)
	}
	if err := o.TimerAdd(ctx, TimerRequest{ServiceRef: "x", EventID: 5}); err == nil || err.Error() != "Conflicting Timer(s) detected! Tatort" {
		t.Errorf("timer conflict not reported: %v", err)
	}
	if u := o.StreamURL("1:0:1:2:3:4:5:0:0:0:", 0); u != "http://127.0.0.1:8001/1:0:1:2:3:4:5:0:0:0:" {
		t.Errorf("stream url %s", u)
	}
}
