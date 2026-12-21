package app

// OpenWebif compatibility.
//
// Apps such as vuplusTV, Kodi's Enigma2 client, dreamDroid or IPTV players
// talk to the receiver through the OpenWebif interface on port 80: the old
// Enigma2 WebInterface XML API under /web/… and OpenWebif's JSON API under
// /api/…, plus /file, /grab and /picon. This file answers those requests
// from NextWebif's own adapter (the native bridge), so OpenWebif is no longer
// needed. Live streams still come from enigma2's stream server (port 8001 /
// 8002) – only the m3u playlists pointing there are produced here.
//
// Formats follow OpenWebif's templates (plugin/controllers/views/web/*.tmpl)
// and models. Requests for endpoints that are not implemented are answered
// with result=false and recorded, see /api/compat/log.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/enigma"
)

const compatWebifVersion = "OWIF 1.5.2"

type obj = map[string]any

// endpoint returns the JSON object and writes the XML form of it.
type compatFn func(ctx context.Context, r *http.Request) (obj, func(x *xb, o obj), error)

// endpoints of NextWebif's own API that share a name with OpenWebif: the
// compat version only answers GET requests that do not come from our UI
var compatShared = map[string]bool{"zap": true, "message": true}

func (s *Server) compatEndpoints() map[string]compatFn {
	return map[string]compatFn{
		"about":               s.cAbout,
		"deviceinfo":          s.cDeviceInfo,
		"statusinfo":          s.cStatusInfo,
		"currenttime":         s.cCurrentTime,
		"getcurrent":          s.cGetCurrent,
		"getservices":         s.cGetServices,
		"getallservices":      s.cGetAllServices,
		"bouquets":            s.cBouquets,
		"epgnow":              s.cEPGBouquet("now"),
		"epgnext":             s.cEPGBouquet("next"),
		"epgnownext":          s.cEPGBouquet("nownext"),
		"epgbouquet":          s.cEPGBouquet("bouquet"),
		"epgmulti":            s.cEPGBouquet("multi"),
		"epgservice":          s.cEPGService(""),
		"epgservicenow":       s.cEPGService("now"),
		"epgservicenext":      s.cEPGService("next"),
		"epgsearch":           s.cEPGSearch,
		"zap":                 s.cZap,
		"remotecontrol":       s.cRemote,
		"powerstate":          s.cPower,
		"vol":                 s.cVol,
		"message":             s.cMessage,
		"tunersignal":         s.cSignal,
		"signal":              s.cSignal,
		"timerlist":           s.cTimerList,
		"timeradd":            s.cTimerAdd,
		"timeraddbyeventid":   s.cTimerAddByEvent,
		"timerdelete":         s.cTimerDelete,
		"timertogglestatus":   s.cTimerToggle,
		"timerchange":         s.cTimerChange,
		"timercleanup":        s.cTimerCleanup,
		"movielist":           s.cMovieList,
		"moviedelete":         s.cMovieDelete,
		"getlocations":        s.cLocations,
		"getcurrlocation":     s.cCurrLocation,
		"gettags":             s.cTags,
		"settings":            s.cSettings,
		"session":             s.cSession,
		"sleeptimer":          s.cSleepTimer,
		"servicelistreload":   s.cReload,
		"getsatellites":       s.cSatellites,
		"servicelistplayable": s.cPlayable,
	}
}

// ---------------------------------------------------------------- routing

// compat sits in front of everything else.
func (s *Server) compat(next http.Handler) http.Handler {
	compatAPI := s.compatEndpoints()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		var kind, name string
		switch {
		case strings.HasPrefix(p, "/web/"):
			kind, name = "web", strings.TrimPrefix(p, "/web/")
		case strings.HasPrefix(p, "/api/") && !strings.Contains(p[5:], "/"):
			name = p[5:]
			_, known := compatAPI[name]
			own := r.Header.Get("X-NextWebif") != ""
			if !known || own || (compatShared[name] && r.Method != http.MethodGet) {
				next.ServeHTTP(w, r)
				return
			}
			kind = "api"
		case p == "/file" || p == "/grab" || strings.HasPrefix(p, "/picon/"):
			kind = "raw"
		default:
			next.ServeHTTP(w, r)
			return
		}
		if !s.compatAuth(w, r) {
			return
		}
		if kind == "raw" {
			switch {
			case p == "/file":
				s.cFile(w, r)
			case p == "/grab":
				s.cGrab(w, r)
			default:
				s.cPicon(w, r)
			}
			return
		}
		if strings.HasSuffix(name, ".m3u") || strings.HasSuffix(name, ".m3u8") || strings.HasSuffix(name, ".xspf") {
			s.cM3U(w, r, name)
			return
		}
		r.ParseForm() // apps send parameters as query or POST form
		fn := compatAPI[name]
		if fn == nil {
			compatLog.add(kind + "/" + name)
			s.compatWrite(w, kind, obj{"result": false, "message": "Not supported by NextWebif: " + name}, simpleXML, http.StatusNotFound)
			return
		}
		c, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		o, render, err := fn(c, r)
		if err != nil {
			o = obj{"result": false, "message": err.Error()}
			render = simpleXML
		}
		s.compatWrite(w, kind, o, render, 200)
	})
}

func (s *Server) compatWrite(w http.ResponseWriter, kind string, o obj, render func(*xb, obj), code int) {
	w.Header().Set("Cache-Control", "no-store")
	if kind == "api" || render == nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(o)
		return
	}
	x := &xb{}
	x.b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	render(x, o)
	w.Header().Set("Content-Type", "application/xhtml+xml; charset=utf-8")
	w.WriteHeader(code)
	io.WriteString(w, x.b.String())
}

// compatAuth: apps use HTTP basic auth. Without a NextWebif password
// everything is open (like OpenWebif's default in the home network), with
// one the password is checked – the user name is ignored, so "root" works.
func (s *Server) compatAuth(w http.ResponseWriter, r *http.Request) bool {
	if s.Cfg.Password == "" || s.validSession(r) {
		return true
	}
	if _, pw, ok := r.BasicAuth(); ok && s.checkPassword(pw) {
		return true
	}
	w.Header().Set("WWW-Authenticate", `Basic realm="NextWebif"`)
	http.Error(w, "Anmeldung erforderlich", http.StatusUnauthorized)
	return false
}

// ---------------------------------------------------------------- unknown endpoints

type compatLogT struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

var compatLog = &compatLogT{seen: map[string]time.Time{}}

func (l *compatLogT) add(name string) {
	l.mu.Lock()
	if len(l.seen) < 200 {
		l.seen[name] = time.Now()
	}
	l.mu.Unlock()
}

func (l *compatLogT) list() []obj {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []obj{}
	for k, t := range l.seen {
		out = append(out, obj{"endpoint": k, "last": t.Unix()})
	}
	sort.Slice(out, func(a, b int) bool { return out[a]["last"].(int64) > out[b]["last"].(int64) })
	return out
}

// ---------------------------------------------------------------- xml builder

type xb struct{ b strings.Builder }

func (x *xb) open(tag string)  { x.b.WriteString("<" + tag + ">") }
func (x *xb) close(tag string) { x.b.WriteString("</" + tag + ">\n") }
func (x *xb) el(tag string, v any) {
	x.b.WriteString("<" + tag + ">" + html.EscapeString(str(v)) + "</" + tag + ">")
}

func str(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func simpleXML(x *xb, o obj) {
	x.open("e2simplexmlresult")
	x.el("e2state", o["result"])
	x.el("e2statetext", o["message"])
	x.close("e2simplexmlresult")
}

func result(msg string) obj { return obj{"result": true, "message": msg} }

// ---------------------------------------------------------------- params

func arg(r *http.Request, names ...string) string {
	for _, n := range names {
		if v := r.Form.Get(n); v != "" {
			return v
		}
	}
	return ""
}

func argInt(r *http.Request, names ...string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(arg(r, names...)), 10, 64)
	return n
}

func argBool(r *http.Request, name string) bool {
	switch strings.ToLower(arg(r, name)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// ---------------------------------------------------------------- info

func (s *Server) infoObj(ctx context.Context) obj {
	info, _ := s.E2.Info(ctx)
	tuners := []obj{}
	for _, t := range info.Tuners {
		tuners = append(tuners, obj{"name": t.Name, "type": t.Type, "live": t.Live, "rec": t.Rec, "stream": t.Stream})
	}
	ifaces := []obj{}
	for _, i := range info.Ifaces {
		ifaces = append(ifaces, obj{"name": i.Name, "mac": i.Mac, "ip": i.IP, "dhcp": true, "mask": "", "gw": "", "v4prefix": 24, "ipv6": "", "firstpublic": nil})
	}
	hdd := []obj{}
	for _, d := range info.Disks {
		hdd = append(hdd, obj{"model": d.Model, "capacity": d.Capacity, "free": d.Free, "mount": d.Mount, "labelled_capacity": d.Capacity, "friendlycapacity": d.Free + " frei von " + d.Capacity})
	}
	distro := strings.ToLower(strings.Fields(info.Image + " openatv")[0])
	imagever := strings.TrimSpace(strings.TrimPrefix(info.Image, strings.Fields(info.Image + " x")[0]))
	return obj{
		"brand": info.Brand, "model": info.Model, "boxtype": strings.ToLower(strings.ReplaceAll(info.Model, " ", "")),
		"machinebuild": strings.ToLower(strings.ReplaceAll(info.Model, " ", "")),
		"chipset":      info.Chipset, "friendlychipsetdescription": "Chipsatz", "friendlychipsettext": info.Chipset,
		"imagedistro": distro, "friendlyimagedistro": info.Image, "imagever": imagever, "oever": "OE-Alliance",
		"enigmaver": info.Enigma, "kernelver": info.Kernel, "driverdate": "", "fp_version": nil,
		"webifver": compatWebifVersion, "uptime": info.Uptime,
		"tuners": tuners, "ifaces": ifaces, "hdd": hdd, "shares": []obj{}, "streams": []obj{},
		"transcoding": info.Transcoding, "lcd": 0, "grabpip": 0, "textinputsupport": false,
		"timerpipzap": false, "timerautoadjust": false, "EX": "", "name": "NextWebif " + Version,
	}
}

func (s *Server) cDeviceInfo(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	o := s.infoObj(ctx)
	o["result"] = true
	o["devicename"] = o["model"]
	return o, func(x *xb, o obj) {
		x.open("e2deviceinfo")
		x.el("e2oeversion", o["oever"])
		x.el("e2enigmaversion", o["enigmaver"])
		x.el("e2distroversion", o["imagedistro"])
		x.el("e2imageversion", o["imagever"])
		x.el("e2driverdate", o["driverdate"])
		x.el("e2webifversion", o["webifver"])
		x.el("e2fpversion", "None")
		x.el("e2devicename", o["model"])
		x.open("e2frontends")
		for _, t := range o["tuners"].([]obj) {
			x.open("e2frontend")
			x.el("e2name", t["name"])
			x.el("e2model", t["type"])
			x.close("e2frontend")
		}
		x.close("e2frontends")
		x.open("e2network")
		for _, i := range o["ifaces"].([]obj) {
			x.open("e2interface")
			x.el("e2name", i["name"])
			x.el("e2mac", i["mac"])
			x.el("e2dhcp", i["dhcp"])
			x.el("e2ip", i["ip"])
			x.el("e2gateway", i["gw"])
			x.el("e2netmask", i["mask"])
			x.close("e2interface")
		}
		x.close("e2network")
		x.open("e2hdds")
		for _, h := range o["hdd"].([]obj) {
			x.open("e2hdd")
			x.el("e2model", h["model"])
			x.el("e2capacity", h["capacity"])
			x.el("e2free", h["free"])
			x.el("e2mount", h["mount"])
			x.close("e2hdd")
		}
		x.close("e2hdds")
		x.close("e2deviceinfo")
	}, nil
}

func (s *Server) currentServiceObj(ctx context.Context) obj {
	st, _ := s.E2.Status(ctx)
	p := strings.Split(st.ServiceRef, ":")
	hexf := func(i int) string {
		if i < len(p) {
			return p[i]
		}
		return "0"
	}
	return obj{
		"name": st.ServiceName, "ref": st.ServiceRef, "namespace": hexf(6), "aspect": 0, "provider": "",
		"width": 0, "height": 0, "apid": 0, "vpid": 0, "pcrpid": 0, "pmtpid": 0, "txtpid": "N/A",
		"tsid": hexf(4), "onid": hexf(5), "sid": hexf(3), "iswidescreen": true,
	}
}

func (s *Server) cAbout(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	info := s.infoObj(ctx)
	svc := s.currentServiceObj(ctx)
	return obj{"result": true, "info": info, "service": svc}, func(x *xb, o obj) {
		i, sv := o["info"].(obj), o["service"].(obj)
		x.open("e2abouts")
		x.open("e2about")
		x.el("e2oeversion", i["oever"])
		x.el("e2enigmaversion", i["enigmaver"])
		x.el("e2distroversion", i["imagedistro"])
		x.el("e2imageversion", i["imagever"])
		x.el("e2driverdate", "")
		x.el("e2webifversion", i["webifver"])
		x.el("e2fpversion", "None")
		x.el("e2model", i["model"])
		if ifs := i["ifaces"].([]obj); len(ifs) > 0 {
			x.el("e2lanmac", ifs[0]["mac"])
			x.el("e2landhcp", ifs[0]["dhcp"])
			x.el("e2lanip", ifs[0]["ip"])
			x.el("e2lanmask", "")
			x.el("e2langw", "")
		}
		if hd := i["hdd"].([]obj); len(hd) > 0 {
			x.open("e2hddinfo")
			x.el("model", hd[0]["model"])
			x.el("capacity", hd[0]["capacity"])
			x.el("free", hd[0]["free"])
			x.el("mount", hd[0]["mount"])
			x.close("e2hddinfo")
		}
		x.open("e2tunerinfo")
		for _, t := range i["tuners"].([]obj) {
			x.open("e2nim")
			x.el("name", t["name"])
			x.el("type", t["type"])
			x.el("live", t["live"])
			x.el("rec", t["rec"])
			x.close("e2nim")
		}
		x.close("e2tunerinfo")
		x.el("e2servicename", sv["name"])
		x.el("e2servicenamespace", sv["namespace"])
		x.el("e2serviceaspect", sv["aspect"])
		x.el("e2serviceprovider", sv["provider"])
		x.el("e2videowidth", sv["width"])
		x.el("e2videoheight", sv["height"])
		x.el("e2servicevideosize", "0x0")
		for _, k := range []string{"apid", "vpid", "pcrpid", "pmtpid", "txtpid", "tsid", "onid", "sid"} {
			x.el("e2"+k, sv[k])
		}
		x.close("e2about")
		x.close("e2abouts")
	}, nil
}

func clock(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).Format("15:04")
}

func (s *Server) cStatusInfo(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	st, err := s.E2.Status(ctx)
	if err != nil {
		return nil, nil, err
	}
	o := obj{
		"inStandby": fmt.Sprint(st.Standby), "isRecording": fmt.Sprint(st.Recording), "isStreaming": "false",
		"volume": st.Volume, "muted": st.Muted, "transcoding": false,
		"currservice_serviceref": st.ServiceRef, "currservice_station": st.ServiceName,
		"currservice_name": "", "currservice_description": "", "currservice_fulldescription": "",
		"currservice_begin": "", "currservice_end": "", "currservice_begin_timestamp": 0, "currservice_end_timestamp": 0,
		"currservice_id": -1, "currservice_filename": recordingPath(st.ServiceRef),
		"Recording_list": "", "Streaming_list": "",
	}
	if e := st.Event; e != nil {
		o["currservice_name"] = e.Title
		o["currservice_description"] = e.Short
		o["currservice_fulldescription"] = strings.TrimSpace(e.Short + "\n" + e.Long)
		o["currservice_begin"] = clock(e.Begin)
		o["currservice_end"] = clock(e.Begin + e.Duration)
		o["currservice_begin_timestamp"] = e.Begin
		o["currservice_end_timestamp"] = e.Begin + e.Duration
		o["currservice_id"] = e.ID
	}
	if st.Recording {
		if ts, err := s.E2.Timers(ctx); err == nil {
			names := []string{}
			for _, t := range ts {
				if t.State == 2 && !t.Justplay {
					names = append(names, t.ServiceName+": "+t.Name)
				}
			}
			o["Recording_list"] = strings.Join(names, "\n")
		}
	}
	return o, nil, nil
}

func (s *Server) cCurrentTime(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	t := time.Now()
	return obj{"status": true, "result": true, "time": fmt.Sprintf("%2d:%02d:%02d", t.Hour(), t.Minute(), t.Second())}, func(x *xb, o obj) {
		x.el("e2currenttime", o["time"])
	}, nil
}

// ---------------------------------------------------------------- services

func bouquetListRef(ref string) (bool, bool) {
	if ref == "" {
		return true, false
	}
	if strings.Contains(ref, `"bouquets.tv"`) {
		return true, false
	}
	if strings.Contains(ref, `"bouquets.radio"`) {
		return true, true
	}
	return false, false
}

func serviceProgram(ref string) int64 {
	p := strings.Split(ref, ":")
	if len(p) > 3 {
		n, _ := strconv.ParseInt(p[3], 16, 64)
		return n
	}
	return 0
}

func (s *Server) servicesOf(ctx context.Context, ref string, pos int) ([]obj, int, error) {
	out := []obj{}
	if list, radio := bouquetListRef(ref); list {
		bqs, err := s.E2.Bouquets(ctx, radio)
		if err != nil {
			return nil, pos, err
		}
		start := 0
		for _, b := range bqs {
			out = append(out, obj{"servicereference": b.Ref, "servicename": b.Name, "pos": 0, "startpos": start, "program": 0})
			if svcs, err := s.E2.Services(ctx, b.Ref); err == nil {
				for _, sv := range svcs {
					if !sv.Marker {
						start++
					}
				}
			}
		}
		return out, pos, nil
	}
	svcs, err := s.E2.Services(ctx, ref)
	if err != nil {
		return nil, pos, err
	}
	for _, sv := range svcs {
		p := 0
		if !sv.Marker {
			pos++
			p = pos
		}
		out = append(out, obj{"servicereference": sv.Ref, "servicename": sv.Name, "pos": p, "program": serviceProgram(sv.Ref)})
	}
	return out, pos, nil
}

func serviceListXML(x *xb, o obj) {
	x.open("e2servicelist")
	for _, sv := range o["services"].([]obj) {
		x.open("e2service")
		x.el("e2servicereference", sv["servicereference"])
		x.el("e2servicename", sv["servicename"])
		x.close("e2service")
	}
	x.close("e2servicelist")
}

func (s *Server) cGetServices(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	svcs, pos, err := s.servicesOf(ctx, arg(r, "sRef"), 0)
	if err != nil {
		return nil, nil, err
	}
	return obj{"result": true, "pos": pos, "services": svcs, "processingtime": "0"}, serviceListXML, nil
}

func (s *Server) cGetAllServices(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	radio := arg(r, "type") == "radio"
	bqs, err := s.E2.Bouquets(ctx, radio)
	if err != nil {
		return nil, nil, err
	}
	out := []obj{}
	pos := 0
	for _, b := range bqs {
		var sub []obj
		sub, pos, _ = s.servicesOf(ctx, b.Ref, pos)
		if sub == nil {
			sub = []obj{}
		}
		out = append(out, obj{"servicereference": b.Ref, "servicename": b.Name, "subservices": sub})
	}
	return obj{"result": true, "services": out}, func(x *xb, o obj) {
		x.open("e2servicelistrecursive")
		for _, b := range o["services"].([]obj) {
			x.open("e2bouquet")
			x.el("e2servicereference", b["servicereference"])
			x.el("e2servicename", b["servicename"])
			x.open("e2servicelist")
			for _, sv := range b["subservices"].([]obj) {
				x.open("e2service")
				x.el("e2servicereference", sv["servicereference"])
				x.el("e2servicename", sv["servicename"])
				x.close("e2service")
			}
			x.close("e2servicelist")
			x.close("e2bouquet")
		}
		x.close("e2servicelistrecursive")
	}, nil
}

func (s *Server) cBouquets(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	bqs, err := s.E2.Bouquets(ctx, arg(r, "stype") == "radio")
	if err != nil {
		return nil, nil, err
	}
	list := [][]string{}
	for _, b := range bqs {
		list = append(list, []string{b.Ref, b.Name})
	}
	return obj{"result": true, "bouquets": list}, nil, nil
}

func (s *Server) cPlayable(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	svcs, _, err := s.servicesOf(ctx, arg(r, "sRef"), 0)
	if err != nil {
		return nil, nil, err
	}
	out := []obj{}
	for _, sv := range svcs {
		out = append(out, obj{"servicereference": sv["servicereference"], "isplayable": true})
	}
	return obj{"result": true, "services": out}, func(x *xb, o obj) {
		x.open("e2servicelistplayable")
		for _, sv := range o["services"].([]obj) {
			x.open("e2serviceplayable")
			x.el("e2servicereference", sv["servicereference"])
			x.el("e2isplayable", sv["isplayable"])
			x.close("e2serviceplayable")
		}
		x.close("e2servicelistplayable")
	}, nil
}

// ---------------------------------------------------------------- epg

func eventObj(e enigma.Event) obj {
	now := time.Now().Unix()
	rem := e.Begin + e.Duration - now
	if rem < 0 || e.Begin > now {
		rem = e.Duration
	}
	return obj{
		"id": e.ID, "begin_timestamp": e.Begin, "duration_sec": e.Duration, "duration": e.Duration / 60,
		"now_timestamp": now, "remaining": rem, "title": e.Title, "shortdesc": e.Short, "longdesc": e.Long,
		"sref": e.ServiceRef, "sname": e.ServiceName, "provider": "", "genre": "", "genreid": 0,
		"begin": clock(e.Begin), "end": clock(e.Begin + e.Duration),
		"date": time.Unix(e.Begin, 0).Format("02.01.2006"), "tleft": rem / 60,
		"progress": progress(e, now),
	}
}

func progress(e enigma.Event, now int64) int64 {
	if e.Duration <= 0 || now < e.Begin {
		return 0
	}
	p := (now - e.Begin) * 100 / e.Duration
	if p > 100 {
		p = 100
	}
	return p
}

func eventListXML(x *xb, o obj) {
	x.open("e2eventlist")
	for _, e := range o["events"].([]obj) {
		x.open("e2event")
		x.el("e2eventid", e["id"])
		x.el("e2eventstart", e["begin_timestamp"])
		x.el("e2eventduration", e["duration_sec"])
		x.el("e2eventcurrenttime", e["now_timestamp"])
		x.el("e2eventtitle", e["title"])
		x.el("e2eventdescription", e["shortdesc"])
		x.el("e2eventdescriptionextended", e["longdesc"])
		x.el("e2eventservicereference", e["sref"])
		x.el("e2eventservicename", e["sname"])
		x.b.WriteString(`<e2eventgenre id="0"></e2eventgenre>`)
		x.close("e2event")
	}
	x.close("e2eventlist")
}

func events(evs []enigma.Event) obj {
	out := []obj{}
	for _, e := range evs {
		out = append(out, eventObj(e))
	}
	return obj{"result": true, "events": out}
}

func (s *Server) cEPGBouquet(mode string) compatFn {
	return func(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
		bref := arg(r, "bRef", "sRef")
		var evs []enigma.Event
		var err error
		switch mode {
		case "now":
			evs, err = s.E2.EPGNow(ctx, bref)
		case "next":
			evs, err = s.E2.EPGNext(ctx, bref)
		case "nownext":
			var nx []enigma.Event
			evs, err = s.E2.EPGNow(ctx, bref)
			if err == nil {
				nx, err = s.E2.EPGNext(ctx, bref)
				// OpenWebif lists now and next of each service one after another
				byRef := map[string]enigma.Event{}
				for _, e := range nx {
					byRef[e.ServiceRef] = e
				}
				merged := []enigma.Event{}
				for _, e := range evs {
					merged = append(merged, e)
					if n, ok := byRef[e.ServiceRef]; ok {
						merged = append(merged, n)
					}
				}
				evs = merged
			}
		default: // bouquet, multi
			from := argInt(r, "time")
			if from <= 0 && mode == "bouquet" {
				evs, err = s.E2.EPGNow(ctx, bref)
				break
			}
			if from <= 0 {
				from = time.Now().Unix()
			}
			to := argInt(r, "endTime")
			if to <= 0 {
				to = from + 24*3600
			} else if to < 100000 { // OpenWebif also accepts minutes
				to = from + to*60
			}
			evs, err = s.E2.EPGMulti(ctx, bref, from, to)
		}
		if err != nil {
			return nil, nil, err
		}
		return events(evs), eventListXML, nil
	}
}

func (s *Server) cEPGService(mode string) compatFn {
	return func(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
		ref := arg(r, "sRef")
		evs, err := s.E2.EPGService(ctx, ref)
		if err != nil {
			return nil, nil, err
		}
		now := time.Now().Unix()
		from, to := argInt(r, "time"), argInt(r, "endTime")
		if to > 0 && to < 100000 {
			base := from
			if base <= 0 {
				base = now
			}
			to = base + to*60
		}
		out := []enigma.Event{}
		for _, e := range evs {
			end := e.Begin + e.Duration
			switch mode {
			case "now":
				if e.Begin <= now && end > now {
					out = append(out, e)
				}
			case "next":
				if e.Begin > now && len(out) == 0 {
					out = append(out, e)
				}
			default:
				if from > 0 && end <= from {
					continue
				}
				if to > 0 && e.Begin >= to {
					continue
				}
				out = append(out, e)
			}
		}
		return events(out), eventListXML, nil
	}
}

func (s *Server) cEPGSearch(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	evs, err := s.E2.EPGSearch(ctx, arg(r, "search"))
	if err != nil {
		return nil, nil, err
	}
	return events(evs), eventListXML, nil
}

func (s *Server) cGetCurrent(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	svc := s.currentServiceObj(ctx)
	now, next := obj{}, obj{}
	if ref, _ := svc["ref"].(string); ref != "" {
		if evs, err := s.E2.EPGService(ctx, ref); err == nil {
			t := time.Now().Unix()
			for _, e := range evs {
				if e.Begin <= t && e.Begin+e.Duration > t {
					now = eventObj(e)
				} else if e.Begin > t && len(next) == 0 {
					next = eventObj(e)
				}
			}
		}
	}
	return obj{"result": true, "info": svc, "now": now, "next": next}, func(x *xb, o obj) {
		sv := o["info"].(obj)
		x.open("e2currentserviceinformation")
		x.open("e2service")
		x.el("e2servicereference", sv["ref"])
		x.el("e2servicename", sv["name"])
		x.el("e2providername", sv["provider"])
		x.el("e2videowidth", sv["width"])
		x.el("e2videoheight", sv["height"])
		x.el("e2servicevideosize", "0x0")
		x.el("e2iswidescreen", "1")
		for _, k := range []string{"apid", "vpid", "pcrpid", "pmtpid", "txtpid", "tsid", "onid", "sid"} {
			x.el("e2"+k, sv[k])
		}
		x.close("e2service")
		x.open("e2eventlist")
		for _, e := range []obj{o["now"].(obj), o["next"].(obj)} {
			x.open("e2event")
			x.el("e2eventservicereference", firstNonEmpty(e["sref"], sv["ref"]))
			x.el("e2eventservicename", firstNonEmpty(e["sname"], sv["name"]))
			x.el("e2eventprovidername", "")
			x.el("e2eventid", e["id"])
			x.el("e2eventname", e["title"])
			x.el("e2eventtitle", e["title"])
			x.el("e2eventdescription", e["shortdesc"])
			x.el("e2eventstart", e["begin_timestamp"])
			x.el("e2eventduration", e["duration_sec"])
			x.el("e2eventremaining", e["remaining"])
			x.el("e2eventcurrenttime", time.Now().Unix())
			x.el("e2eventdescriptionextended", e["longdesc"])
			x.b.WriteString(`<e2eventgenre id="0"></e2eventgenre>`)
			x.close("e2event")
		}
		x.close("e2eventlist")
		x.close("e2currentserviceinformation")
	}, nil
}

func firstNonEmpty(a, b any) any {
	if str(a) != "" {
		return a
	}
	return b
}

// ---------------------------------------------------------------- control

func (s *Server) cZap(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	ref := arg(r, "sRef")
	if ref == "" {
		return obj{"result": false, "message": "Missing mandatory parameter 'sRef'"}, simpleXML, nil
	}
	if err := s.E2.Zap(ctx, ref); err != nil {
		return nil, nil, err
	}
	name := arg(r, "title")
	if name == "" {
		name = ref
	}
	return result(fmt.Sprintf("Active service is now '%s'", name)), simpleXML, nil
}

func (s *Server) cRemote(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	code := argInt(r, "command")
	if code <= 0 {
		return obj{"result": false, "message": "The parameter 'command' must be a number"}, remoteXML, nil
	}
	if err := s.E2.Key(ctx, int(code), arg(r, "type") == "long"); err != nil {
		return nil, nil, err
	}
	return result(fmt.Sprintf("RC command '%d' has been issued", code)), remoteXML, nil
}

func remoteXML(x *xb, o obj) {
	x.open("e2remotecontrol")
	x.el("e2result", o["result"])
	x.el("e2resulttext", o["message"])
	x.close("e2remotecontrol")
}

func (s *Server) cPower(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	if ns := arg(r, "newstate"); ns != "" {
		n, err := strconv.Atoi(ns)
		if err != nil {
			return obj{"result": false, "message": "wrong newstate"}, simpleXML, nil
		}
		if err := s.E2.Power(ctx, n); err != nil {
			return nil, nil, err
		}
		if n == 1 || n == 2 || n == 3 {
			return obj{"result": true, "instandby": false}, powerXML, nil
		}
		time.Sleep(600 * time.Millisecond)
	}
	st, err := s.E2.Status(ctx)
	if err != nil {
		return nil, nil, err
	}
	return obj{"result": true, "instandby": st.Standby}, powerXML, nil
}

func powerXML(x *xb, o obj) {
	x.open("e2powerstate")
	x.el("e2instandby", strings.ToLower(str(o["instandby"])))
	x.close("e2powerstate")
}

func (s *Server) cVol(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	set := arg(r, "set")
	msg := "Status"
	switch {
	case set == "" || set == "state":
	case set == "up" || set == "down" || set == "mute":
		if err := s.E2.Volume(ctx, set); err != nil {
			return nil, nil, err
		}
		msg = "Volume changed"
	case strings.HasPrefix(set, "set"):
		n, err := strconv.Atoi(set[3:])
		if err != nil || n < 0 || n > 100 {
			return obj{"result": false, "message": "Wrong parameter format 'set=" + set + "'. Use set=set15"}, volXML, nil
		}
		if err := s.E2.Volume(ctx, "set"+strconv.Itoa(n)); err != nil {
			return nil, nil, err
		}
		msg = "Volume set to " + strconv.Itoa(n)
	default:
		return obj{"result": false, "message": "Unknown Volume command " + set}, volXML, nil
	}
	st, err := s.E2.Status(ctx)
	if err != nil {
		return nil, nil, err
	}
	return obj{"result": true, "message": msg, "current": st.Volume, "ismute": st.Muted}, volXML, nil
}

func volXML(x *xb, o obj) {
	x.open("e2volume")
	x.el("e2result", o["result"])
	x.el("e2resulttext", o["message"])
	x.el("e2current", o["current"])
	x.el("e2ismuted", o["ismute"])
	x.close("e2volume")
}

func (s *Server) cMessage(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	text := arg(r, "text")
	if text == "" {
		return obj{"result": false, "message": "Missing mandatory parameter 'text'"}, simpleXML, nil
	}
	timeout := int(argInt(r, "timeout"))
	if timeout == 0 {
		timeout = -1
	}
	if err := s.E2.Message(ctx, text, int(argInt(r, "type")), timeout); err != nil {
		return nil, nil, err
	}
	return result("Message sent successfully!"), simpleXML, nil
}

func (s *Server) cSignal(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	sg, err := s.E2.Signal(ctx)
	if err != nil {
		return nil, nil, err
	}
	db := strings.TrimSuffix(strings.TrimSpace(sg.DB), " dB")
	return obj{"result": true, "snr": sg.SNR, "snr_db": db, "agc": sg.AGC, "ber": sg.BER, "inStandby": "false", "tunertype": "", "tunernumber": 0}, func(x *xb, o obj) {
		x.open("e2frontendstatus")
		x.el("e2snrdb", str(o["snr_db"])+" dB")
		x.el("e2snr", str(o["snr"])+" %")
		x.el("e2ber", o["ber"])
		x.el("e2acg", str(o["agc"])+" %")
		x.close("e2frontendstatus")
	}, nil
}

func (s *Server) cSleepTimer(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	return obj{"result": true, "enabled": false, "minutes": 60, "action": "standby", "message": "Sleeptimer is not supported by NextWebif"}, func(x *xb, o obj) {
		x.open("e2sleeptimer")
		x.el("e2enabled", "False")
		x.el("e2minutes", 60)
		x.el("e2action", "standby")
		x.el("e2text", o["message"])
		x.close("e2sleeptimer")
	}, nil
}

func (s *Server) cReload(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	mode := int(argInt(r, "mode"))
	if err := s.E2.ReloadServices(ctx, mode); err != nil {
		return nil, nil, err
	}
	return result("reloaded"), simpleXML, nil
}

func (s *Server) cSatellites(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	return obj{"result": true, "satellites": []obj{}}, func(x *xb, o obj) { x.el("e2satellitelist", "") }, nil
}

func (s *Server) cSession(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	b := make([]byte, 16)
	rand.Read(b)
	sid := hex.EncodeToString(b)
	return obj{"result": true, "sessionid": sid}, func(x *xb, o obj) { x.el("e2sessionid", o["sessionid"]) }, nil
}

func (s *Server) cSettings(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	st, err := s.E2.Settings(ctx)
	if err != nil {
		return nil, nil, err
	}
	list := [][]string{}
	for _, v := range st {
		list = append(list, []string{v.Key, v.Value})
	}
	return obj{"result": true, "settings": list}, func(x *xb, o obj) {
		x.open("e2settings")
		for _, kv := range o["settings"].([][]string) {
			x.open("e2setting")
			x.el("e2settingname", kv[0])
			x.el("e2settingvalue", kv[1])
			x.close("e2setting")
		}
		x.close("e2settings")
	}, nil
}

// ---------------------------------------------------------------- timers

func timerObj(t enigma.Timer) obj {
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	real := func(ts int64) string { return time.Unix(ts, 0).Format("02.01.2006 15:04") }
	return obj{
		"serviceref": t.ServiceRef, "servicename": t.ServiceName, "eit": t.EventID, "name": t.Name,
		"description": t.Description, "descriptionextended": "", "disabled": b2i(t.Disabled),
		"begin": t.Begin, "end": t.End, "duration": t.End - t.Begin, "startprepare": t.Begin - 20,
		"justplay": b2i(t.Justplay), "afterevent": 3, "dirname": "", "tags": "", "logentries": []any{},
		"filename": "", "backoff": 0, "nextactivation": nil, "firsttryprepare": true, "state": t.State,
		"repeated": t.Repeated, "dontsave": 0, "cancelled": false, "toggledisabled": 1 - b2i(t.Disabled),
		"toggledisabledimg": map[bool]string{true: "off", false: "on"}[t.Disabled], "always_zap": 0, "pipzap": 0,
		"realbegin": real(t.Begin), "realend": real(t.End), "asrefs": "", "allow_duplicate": 1, "autoadjust": 0,
		"recordingtype": "normal", "isAutoTimer": 0, "ice_timer_id": nil,
		"vpsplugin_enabled": false, "vpsplugin_overwrite": false, "vpsplugin_time": -1,
	}
}

func (s *Server) cTimerList(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	ts, err := s.E2.Timers(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := []obj{}
	for _, t := range ts {
		out = append(out, timerObj(t))
	}
	loc := s.movieDir(ctx)
	return obj{"result": true, "timers": out, "locations": []string{loc}, "default": loc}, func(x *xb, o obj) {
		x.open("e2timerlist")
		for _, t := range o["timers"].([]obj) {
			x.open("e2timer")
			x.el("e2servicereference", t["serviceref"])
			x.el("e2servicename", t["servicename"])
			x.el("e2eit", t["eit"])
			x.el("e2name", t["name"])
			x.el("e2description", t["description"])
			x.el("e2descriptionextended", "")
			x.el("e2disabled", t["disabled"])
			x.el("e2timebegin", t["begin"])
			x.el("e2timeend", t["end"])
			x.el("e2duration", t["duration"])
			x.el("e2startprepare", t["startprepare"])
			x.el("e2justplay", t["justplay"])
			x.el("e2afterevent", t["afterevent"])
			x.el("e2location", "")
			x.el("e2tags", "")
			x.el("e2logentries", "")
			x.el("e2filename", "")
			x.el("e2backoff", 0)
			x.el("e2nextactivation", "")
			x.el("e2firsttryprepare", "True")
			x.el("e2state", t["state"])
			x.el("e2repeated", t["repeated"])
			x.el("e2dontsave", 0)
			x.el("e2cancled", "False")
			x.el("e2toggledisabled", t["toggledisabled"])
			x.el("e2toggledisabledimg", t["toggledisabledimg"])
			x.el("e2alwayszap", 0)
			x.el("e2pipzap", 0)
			x.close("e2timer")
		}
		x.close("e2timerlist")
	}, nil
}

func (s *Server) cTimerAdd(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	t := enigma.TimerRequest{
		ServiceRef: arg(r, "sRef"), Name: arg(r, "name"), Description: arg(r, "description"),
		Begin: argInt(r, "begin"), End: argInt(r, "end"), Justplay: argBool(r, "justplay"), Repeated: int(argInt(r, "repeated")),
	}
	if t.ServiceRef == "" || t.Begin == 0 || t.End == 0 {
		return obj{"result": false, "message": "Missing mandatory parameter (sRef, begin, end)"}, simpleXML, nil
	}
	if err := s.E2.TimerAdd(ctx, t); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	return result(fmt.Sprintf("Timer '%s' added", t.Name)), simpleXML, nil
}

func (s *Server) cTimerAddByEvent(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	t := enigma.TimerRequest{ServiceRef: arg(r, "sRef"), EventID: int(argInt(r, "eventid")), Justplay: argBool(r, "justplay")}
	if t.ServiceRef == "" || t.EventID == 0 {
		return obj{"result": false, "message": "Missing mandatory parameter (sRef, eventid)"}, simpleXML, nil
	}
	if err := s.E2.TimerAdd(ctx, t); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	return result("Timer added"), simpleXML, nil
}

func (s *Server) cTimerDelete(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	if err := s.E2.TimerDelete(ctx, arg(r, "sRef"), argInt(r, "begin"), argInt(r, "end")); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	return result("The timer has been deleted successfully"), simpleXML, nil
}

func (s *Server) cTimerToggle(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	if err := s.E2.TimerToggle(ctx, arg(r, "sRef"), argInt(r, "begin"), argInt(r, "end")); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	return result("Timer toggled"), simpleXML, nil
}

func (s *Server) cTimerChange(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	oldRef := arg(r, "channelOld")
	if oldRef == "" {
		oldRef = arg(r, "sRef")
	}
	ob, oe := argInt(r, "beginOld"), argInt(r, "endOld")
	if oldRef == "" || ob == 0 || oe == 0 {
		return obj{"result": false, "message": "Missing mandatory parameter (channelOld, beginOld, endOld)"}, simpleXML, nil
	}
	// keep the old values for fields the request leaves out
	var old enigma.Timer
	if ts, err := s.E2.Timers(ctx); err == nil {
		for _, t := range ts {
			if t.ServiceRef == oldRef && t.Begin == ob && t.End == oe {
				old = t
			}
		}
	}
	nt := enigma.TimerRequest{
		ServiceRef: firstStr(arg(r, "sRef"), oldRef), Name: firstStr(arg(r, "name"), old.Name),
		Description: firstStr(arg(r, "description"), old.Description),
		Begin:       argInt(r, "begin"), End: argInt(r, "end"), Justplay: argBool(r, "justplay"), Repeated: int(argInt(r, "repeated")),
	}
	if nt.Begin == 0 {
		nt.Begin = ob
	}
	if nt.End == 0 {
		nt.End = oe
	}
	if err := s.E2.TimerDelete(ctx, oldRef, ob, oe); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	if err := s.E2.TimerAdd(ctx, nt); err != nil {
		// put the old timer back
		s.E2.TimerAdd(ctx, enigma.TimerRequest{ServiceRef: oldRef, Name: old.Name, Description: old.Description, Begin: ob, End: oe, Justplay: old.Justplay, Repeated: old.Repeated})
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	if argBool(r, "disabled") {
		s.E2.TimerToggle(ctx, nt.ServiceRef, nt.Begin, nt.End)
	}
	return result(fmt.Sprintf("Timer '%s' changed", nt.Name)), simpleXML, nil
}

func firstStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Server) cTimerCleanup(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	return result("List of Timers has been cleaned"), simpleXML, nil
}

// ---------------------------------------------------------------- movies

func (s *Server) movieDir(ctx context.Context) string {
	if ml, err := s.E2.Movies(ctx, ""); err == nil && ml.Directory != "" {
		return strings.TrimRight(ml.Directory, "/") + "/"
	}
	return "/media/hdd/movie/"
}

func (s *Server) cMovieList(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	ml, err := s.E2.Movies(ctx, arg(r, "dirname"))
	if err != nil {
		return nil, nil, err
	}
	movies := []obj{}
	for _, m := range ml.Movies {
		movies = append(movies, obj{
			"fullname": m.Ref, "serviceref": m.Ref, "eventname": m.Title, "description": m.Description,
			"descriptionExtended": "", "servicename": m.Service, "recordingtime": m.Begin,
			"begintime": time.Unix(m.Begin, 0).Format("Mon 02.01.2006 15:04"), "length": m.Length,
			"lengthString": m.Length, "tags": "", "filename": m.Filename, "filename_stripped": filepath.Base(m.Filename),
			"filesize": m.Size, "filesize_readable": humanSize(m.Size), "lastseen": 0,
		})
	}
	dir := strings.TrimRight(ml.Directory, "/") + "/"
	bookmarks := []string{}
	for _, f := range ml.Folders {
		bookmarks = append(bookmarks, f)
	}
	return obj{"result": true, "movies": movies, "bookmarks": bookmarks, "directory": dir}, func(x *xb, o obj) {
		x.open("e2movielist")
		for _, m := range o["movies"].([]obj) {
			x.open("e2movie")
			x.el("e2servicereference", m["fullname"])
			x.el("e2title", m["eventname"])
			x.el("e2description", m["description"])
			x.el("e2descriptionextended", "")
			x.el("e2servicename", m["servicename"])
			x.el("e2time", m["recordingtime"])
			x.el("e2length", m["length"])
			x.el("e2tags", "")
			x.el("e2filename", m["filename"])
			x.el("e2filesize", m["filesize"])
			x.close("e2movie")
		}
		x.open("e2locations")
		for _, b := range o["bookmarks"].([]string) {
			x.el("e2location", b)
		}
		x.close("e2locations")
		x.close("e2movielist")
	}, nil
}

func humanSize(n int64) string {
	switch {
	case n > 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n > 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%d kB", n/1024)
}

func (s *Server) cMovieDelete(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	ref := arg(r, "sRef")
	if ref == "" {
		return obj{"result": false, "message": "Missing mandatory parameter 'sRef'"}, simpleXML, nil
	}
	if err := s.E2.MovieDelete(ctx, ref); err != nil {
		return obj{"result": false, "message": err.Error()}, simpleXML, nil
	}
	return result("The movie has been deleted successfully"), simpleXML, nil
}

func locationsXML(x *xb, o obj) {
	x.open("e2locations")
	if l, ok := o["locations"].([]string); ok {
		for _, v := range l {
			x.el("e2location", v)
		}
	} else {
		x.el("e2location", o["location"])
	}
	x.close("e2locations")
}

func (s *Server) cLocations(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	d := s.movieDir(ctx)
	return obj{"result": true, "locations": []string{d}, "default": d}, locationsXML, nil
}

func (s *Server) cCurrLocation(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	return obj{"result": true, "location": s.movieDir(ctx)}, locationsXML, nil
}

func (s *Server) cTags(ctx context.Context, r *http.Request) (obj, func(*xb, obj), error) {
	return obj{"result": true, "tags": []string{}}, func(x *xb, o obj) { x.el("e2tags", "") }, nil
}

// ---------------------------------------------------------------- playlists, files, grab, picons

func (s *Server) streamHostPort(r *http.Request, port int) string {
	host := s.Cfg.Stream.PublicHost
	if host == "" {
		host = requestHost(r)
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("%s:%d", host, port)
}

// webBase is this server as the client reached it, with the client's
// credentials so that players can open /file links.
func webBase(r *http.Request) string {
	auth := ""
	if u, p, ok := r.BasicAuth(); ok {
		auth = url.UserPassword(u, p).String() + "@"
	}
	return "http://" + auth + r.Host
}

func (s *Server) liveURL(r *http.Request, ref string) string {
	port := s.Cfg.Stream.Port
	if r.Form.Get("device") == "phone" && s.Cfg.Stream.TranscodePort > 0 {
		port = s.Cfg.Stream.TranscodePort
	}
	if p := argInt(r, "port"); p > 0 && p < 65536 {
		port = int(p)
	}
	if port == s.Cfg.Stream.Port {
		// descrambled by the softcam's stream relay
		if host, rp, ok := s.streamRelay(ref); ok {
			hp := s.streamHostPort(r, rp)
			if !isLoopback(host) {
				hp = net.JoinHostPort(host, strconv.Itoa(rp))
			}
			return fmt.Sprintf("http://%s/%s", hp, relayKey(ref))
		}
	}
	auth := ""
	if s.Cfg.OpenWebifUser != "" {
		auth = url.UserPassword(s.Cfg.OpenWebifUser, s.Cfg.OpenWebifPassword).String() + "@"
	}
	return fmt.Sprintf("http://%s%s/%s", auth, s.streamHostPort(r, port), ref)
}

func (s *Server) cM3U(w http.ResponseWriter, r *http.Request, name string) {
	r.ParseForm()
	c, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXTVLCOPT:http-reconnect=true\n")
	base := strings.TrimSuffix(strings.TrimSuffix(name, ".m3u8"), ".m3u")
	switch base {
	case "stream", "streamcurrent":
		ref := arg(r, "ref", "sRef")
		title := arg(r, "name")
		if base == "streamcurrent" || ref == "" {
			st, _ := s.E2.Status(c)
			ref, title = st.ServiceRef, st.ServiceName
		}
		if title != "" {
			fmt.Fprintf(&b, "#EXTINF:-1,%s\n", title)
		}
		b.WriteString(s.liveURL(r, ref) + "\n")
	case "services":
		svcs, err := s.E2.Services(c, arg(r, "bRef", "sRef"))
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		for _, sv := range svcs {
			if sv.Marker {
				continue
			}
			fmt.Fprintf(&b, "#EXTINF:-1,%s\n%s\n", sv.Name, s.liveURL(r, sv.Ref))
		}
	case "ts", "movielist", "video":
		file := arg(r, "file")
		if file == "" {
			file = recordingPath(arg(r, "sRef", "ref"))
		}
		if file == "" {
			http.Error(w, "file fehlt", 400)
			return
		}
		fmt.Fprintf(&b, "#EXTINF:-1,%s\n%s/file?file=%s\n", strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)), webBase(r), url.QueryEscape(file))
	default:
		compatLog.add("web/" + name)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/x-mpegurl")
	if fn := arg(r, "fname"); fn != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%s.m3u8", bouquetSafe(fn)))
	}
	io.WriteString(w, b.String())
}

func (s *Server) cFile(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	file := arg(r, "file")
	if file == "" {
		http.Error(w, "file fehlt", 400)
		return
	}
	file = filepath.Clean(file)
	switch arg(r, "action") {
	case "stream":
		w.Header().Set("Content-Type", "application/x-mpegurl")
		fmt.Fprintf(w, "#EXTM3U\n#EXTVLCOPT:http-reconnect=true\n#EXTINF:-1,%s\n%s/file?action=download&file=%s\n",
			filepath.Base(file), webBase(r), url.QueryEscape(file))
		return
	case "delete":
		http.Error(w, "nicht unterstützt", 403)
		return
	}
	if _, err := os.Stat(file); err != nil {
		http.Error(w, "File '"+file+"' not found", 404)
		return
	}
	s.serveMedia(w, r, file)
}

func (s *Server) cGrab(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	mode := ""
	switch {
	case r.Form.Has("o") && !r.Form.Has("v"), arg(r, "mode") == "osd":
		mode = "osd"
	case r.Form.Has("v"), arg(r, "mode") == "video":
		mode = "video"
	}
	width := int(argInt(r, "r"))
	if width <= 0 {
		width = 1280
	}
	c, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	body, ct, err := s.E2.Screenshot(c, mode, width)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, body)
}

func (s *Server) cPicon(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Path)
	if !strings.HasSuffix(strings.ToLower(name), ".png") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	for _, dir := range s.Cfg.PiconDirs {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			w.Header().Set("Cache-Control", "max-age=86400")
			http.ServeFile(w, r, p)
			return
		}
	}
	http.NotFound(w, r)
}
