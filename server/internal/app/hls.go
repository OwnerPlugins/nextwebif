package app

// HLS output for Safari / iPhone / iPad.
//
// Apple devices play HLS natively and far more reliably than MPEG-TS through
// Media Source Extensions. The receiver's MPEG-TS stream is cut into short
// segments – no transcoding, no CPU load worth mentioning:
//
//   - cuts happen on video keyframes (random_access_indicator), so every
//     segment starts cleanly, segment length comes from the PCR clock
//   - every segment starts with PAT + PMT
//   - the PMT is rewritten to contain the video and ONE audio track that
//     Apple can decode (AAC > AC-3 > E-AC-3 > MP2), teletext/subtitles are
//     dropped; a different track can be picked with &audio=N
//
// A session lives as long as the player asks for playlists/segments and is
// closed 25 s after the last request (or explicitly when zapping).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tsPacket      = 188
	hlsTargetSec  = 1.0
	hlsKeep       = 12
	hlsIdle       = 25 * time.Second
	hlsMaxSession = 4
)

// ---------------------------------------------------------------- TS parsing

func tsPID(p []byte) int   { return int(p[1]&0x1f)<<8 | int(p[2]) }
func tsPUSI(p []byte) bool { return p[1]&0x40 != 0 }

// adaptation returns flags and the PCR base (90 kHz) if present.
func tsAdaptation(p []byte) (rai bool, pcr int64, hasPCR bool) {
	afc := (p[3] >> 4) & 3
	if afc != 2 && afc != 3 {
		return
	}
	l := int(p[4])
	if l < 1 || 5+l > tsPacket {
		return
	}
	flags := p[5]
	rai = flags&0x40 != 0
	if flags&0x10 != 0 && l >= 7 {
		pcr = int64(p[6])<<25 | int64(p[7])<<17 | int64(p[8])<<9 | int64(p[9])<<1 | int64(p[10])>>7
		hasPCR = true
	}
	return
}

// tsPayload returns the payload of a packet (after adaptation field).
func tsPayload(p []byte) []byte {
	afc := (p[3] >> 4) & 3
	switch afc {
	case 1:
		return p[4:]
	case 3:
		off := 5 + int(p[4])
		if off < tsPacket {
			return p[off:]
		}
	}
	return nil
}

// section returns the PSI section of a single-packet table (PAT/PMT).
func tsSection(p []byte) []byte {
	pl := tsPayload(p)
	if len(pl) < 1 || !tsPUSI(p) {
		return nil
	}
	ptr := int(pl[0])
	if 1+ptr+3 > len(pl) {
		return nil
	}
	sec := pl[1+ptr:]
	n := 3 + (int(sec[1]&0x0f)<<8 | int(sec[2]))
	if n > len(sec) {
		return nil
	}
	return sec[:n]
}

// mpegCRC32 is the non-reflected CRC used by MPEG-TS sections.
func mpegCRC32(b []byte) uint32 {
	crc := uint32(0xffffffff)
	for _, x := range b {
		crc ^= uint32(x) << 24
		for i := 0; i < 8; i++ {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

type esInfo struct {
	typ  byte
	pid  int
	desc []byte
}

func (e esInfo) isVideo() bool {
	switch e.typ {
	case 0x01, 0x02, 0x1b, 0x24, 0x10:
		return true
	}
	return false
}

func hasDesc(desc []byte, tag byte) bool {
	for i := 0; i+2 <= len(desc); {
		t, l := desc[i], int(desc[i+1])
		if t == tag {
			return true
		}
		i += 2 + l
	}
	return false
}

// audioRank: lower is better for Apple, -1 = not audio / not playable.
func (e esInfo) audioRank() int {
	switch e.typ {
	case 0x0f: // AAC ADTS
		return 0
	case 0x81: // AC-3 (ATSC style)
		return 1
	case 0x87: // E-AC-3
		return 2
	case 0x03, 0x04: // MPEG-1/2 audio (MP2) – last resort
		return 4
	case 0x06:
		if hasDesc(e.desc, 0x6a) { // AC-3
			return 1
		}
		if hasDesc(e.desc, 0x7a) { // E-AC-3
			return 2
		}
	}
	return -1
}

type pmtInfo struct {
	pcrPID   int
	video    *esInfo
	audios   []esInfo
	progInfo []byte
	header   []byte // table_id .. last_section_number (8 bytes)
}

func parsePMT(sec []byte) (*pmtInfo, error) {
	if len(sec) < 16 || sec[0] != 0x02 {
		return nil, errors.New("no PMT")
	}
	end := len(sec) - 4
	pi := &pmtInfo{pcrPID: int(sec[8]&0x1f)<<8 | int(sec[9]), header: append([]byte(nil), sec[:8]...)}
	pil := int(sec[10]&0x0f)<<8 | int(sec[11])
	if 12+pil > end {
		return nil, errors.New("bad PMT")
	}
	pi.progInfo = append([]byte(nil), sec[12:12+pil]...)
	for i := 12 + pil; i+5 <= end; {
		e := esInfo{typ: sec[i], pid: int(sec[i+1]&0x1f)<<8 | int(sec[i+2])}
		l := int(sec[i+3]&0x0f)<<8 | int(sec[i+4])
		if i+5+l > end {
			break
		}
		e.desc = append([]byte(nil), sec[i+5:i+5+l]...)
		if e.isVideo() && pi.video == nil {
			v := e
			pi.video = &v
		} else if e.audioRank() >= 0 {
			pi.audios = append(pi.audios, e)
		}
		i += 5 + l
	}
	return pi, nil
}

// chooseAudio picks the n-th audio track (n>0) or the best one for Apple.
func (pi *pmtInfo) chooseAudio(n int) *esInfo {
	if len(pi.audios) == 0 {
		return nil
	}
	if n > 0 && n < len(pi.audios) {
		return &pi.audios[n]
	}
	best := 0
	for i, a := range pi.audios {
		if a.audioRank() < pi.audios[best].audioRank() {
			best = i
		}
	}
	return &pi.audios[best]
}

// buildPMT writes a single-packet PMT with only video + one audio stream.
func buildPMT(pid int, pi *pmtInfo, audio *esInfo, cc byte) []byte {
	var body []byte
	body = append(body, byte(0xe0|pi.pcrPID>>8), byte(pi.pcrPID))
	body = append(body, byte(0xf0|len(pi.progInfo)>>8), byte(len(pi.progInfo)))
	body = append(body, pi.progInfo...)
	for _, e := range []*esInfo{pi.video, audio} {
		if e == nil {
			continue
		}
		body = append(body, e.typ, byte(0xe0|e.pid>>8), byte(e.pid), byte(0xf0|len(e.desc)>>8), byte(len(e.desc)))
		body = append(body, e.desc...)
	}
	sec := append([]byte(nil), pi.header...)
	secLen := 5 + len(body) + 4 // bytes after section_length: 5 header bytes + body + CRC
	sec[1] = 0xb0 | byte(secLen>>8)
	sec[2] = byte(secLen)
	sec = append(sec, body...)
	crc := mpegCRC32(sec)
	sec = append(sec, byte(crc>>24), byte(crc>>16), byte(crc>>8), byte(crc))

	pkt := make([]byte, tsPacket)
	pkt[0] = 0x47
	pkt[1] = 0x40 | byte(pid>>8)
	pkt[2] = byte(pid)
	pkt[3] = 0x10 | (cc & 0x0f)
	pkt[4] = 0 // pointer field
	copy(pkt[5:], sec)
	for i := 5 + len(sec); i < tsPacket; i++ {
		pkt[i] = 0xff
	}
	return pkt
}

// isKeyframeStart looks into the first packet of a video PES and reports
// whether it starts a random access point (used when the broadcaster does
// not set random_access_indicator).
func isKeyframeStart(p []byte, typ byte) bool {
	pl := tsPayload(p)
	if len(pl) < 9 || pl[0] != 0 || pl[1] != 0 || pl[2] != 1 {
		return false
	}
	off := 9 + int(pl[8])
	if off >= len(pl) {
		return false
	}
	es := pl[off:]
	for i := 0; i+4 < len(es); i++ {
		if es[i] != 0 || es[i+1] != 0 || es[i+2] != 1 {
			continue
		}
		b := es[i+3]
		switch typ {
		case 0x1b: // H.264: IDR slice or SPS
			if t := b & 0x1f; t == 5 || t == 7 {
				return true
			}
		case 0x24: // HEVC: IDR/CRA or VPS/SPS
			if t := (b >> 1) & 0x3f; t == 32 || t == 33 || (t >= 16 && t <= 21) {
				return true
			}
		default: // MPEG-1/2: sequence header or GOP header
			if b == 0xb3 || b == 0xb8 {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------- segmenter

type hlsSegment struct {
	seq  int
	dur  float64
	data []byte
}

type hlsSession struct {
	id, ref, mode string
	audio         int

	mu       sync.Mutex
	cond     *sync.Cond
	segs     []*hlsSegment
	nextSeq  int
	err      error
	done     bool
	lastUse  time.Time
	cancel   context.CancelFunc
	maxDur   float64
	started  time.Time
	firstSeq int
}

func newHLSSession(id, ref, mode string, audio int) *hlsSession {
	s := &hlsSession{id: id, ref: ref, mode: mode, audio: audio, lastUse: time.Now(), started: time.Now(), maxDur: hlsTargetSec}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func (h *hlsSession) touch() {
	h.mu.Lock()
	h.lastUse = time.Now()
	h.mu.Unlock()
}

func (h *hlsSession) push(seg *hlsSegment) {
	h.mu.Lock()
	seg.seq = h.nextSeq
	h.nextSeq++
	h.segs = append(h.segs, seg)
	if len(h.segs) > hlsKeep {
		h.segs = h.segs[len(h.segs)-hlsKeep:]
	}
	if seg.dur > h.maxDur {
		h.maxDur = seg.dur
	}
	h.cond.Broadcast()
	h.mu.Unlock()
}

func (h *hlsSession) finish(err error) {
	h.mu.Lock()
	h.done, h.err = true, err
	h.cond.Broadcast()
	h.mu.Unlock()
}

// run reads the transport stream and cuts it into segments.
func (h *hlsSession) run(src io.Reader) error {
	buf := make([]byte, tsPacket*256)
	var (
		carry     []byte
		pmtPID    = -1
		pmt       *pmtInfo
		audio     *esInfo
		patPkt    []byte
		pmtSec    *pmtInfo
		patCC     byte
		pmtCC     byte
		cur       []byte
		segStart  int64 = -1
		lastPCR   int64 = -1
		wallStart       = time.Now()
		keep            = map[int]bool{}
	)
	flush := func(now int64) {
		if len(cur) == 0 {
			return
		}
		dur := 0.0
		if segStart >= 0 && now >= 0 {
			d := now - segStart
			if d < 0 {
				d += 1 << 33
			}
			dur = float64(d) / 90000
		}
		if dur <= 0 || dur > 30 {
			dur = time.Since(wallStart).Seconds()
		}
		h.push(&hlsSegment{dur: dur, data: cur})
		cur = nil
		segStart = now
		wallStart = time.Now()
	}
	// every segment starts with PAT + (rewritten) PMT, continuity counters
	// keep counting so decoders see a clean sequence
	startSeg := func() {
		if patPkt != nil {
			p := append([]byte(nil), patPkt...)
			p[3] = p[3]&0xf0 | patCC&0x0f
			patCC++
			cur = append(cur, p...)
		}
		if pmtSec != nil {
			cur = append(cur, buildPMT(pmtPID, pmtSec, audio, pmtCC)...)
			pmtCC++
		}
	}
	for {
		n, err := src.Read(buf)
		if n > 0 {
			data := append(carry, buf[:n]...)
			// resync on 0x47
			i := 0
			for i < len(data) && data[i] != 0x47 {
				i++
			}
			for ; i+tsPacket <= len(data); i += tsPacket {
				p := data[i : i+tsPacket]
				if p[0] != 0x47 {
					// lost sync: skip ahead to the next sync byte
					j := i + 1
					for j < len(data) && data[j] != 0x47 {
						j++
					}
					i = j - tsPacket
					continue
				}
				pid := tsPID(p)
				switch {
				case pid == 0:
					if sec := tsSection(p); sec != nil && len(sec) >= 12 && sec[0] == 0x00 {
						for k := 8; k+4 <= len(sec)-4; k += 4 {
							prog := int(sec[k])<<8 | int(sec[k+1])
							if prog != 0 {
								pmtPID = int(sec[k+2]&0x1f)<<8 | int(sec[k+3])
								break
							}
						}
						patPkt = append([]byte(nil), p...)
					}
					continue
				case pid == pmtPID:
					if sec := tsSection(p); sec != nil {
						if pi, err := parsePMT(sec); err == nil && (pmt == nil || pi.video != nil) {
							pmt = pi
							audio = pmt.chooseAudio(h.audio)
							keep = map[int]bool{pmt.pcrPID: true}
							if pmt.video != nil {
								keep[pmt.video.pid] = true
							}
							if audio != nil {
								keep[audio.pid] = true
							}
							pmtSec = pmt
						}
					}
					continue
				}
				if pmt == nil || !keep[pid] {
					continue
				}
				rai, pcr, hasPCR := tsAdaptation(p)
				if hasPCR && pid == pmt.pcrPID {
					lastPCR = pcr
					if segStart < 0 {
						segStart = pcr
					}
				}
				isVideo := pmt.video != nil && pid == pmt.video.pid
				// cut on a keyframe once the segment is long enough
				if isVideo && tsPUSI(p) && (rai || isKeyframeStart(p, pmt.video.typ)) {
					elapsed := 0.0
					if segStart >= 0 && lastPCR >= 0 {
						d := lastPCR - segStart
						if d < 0 {
							d += 1 << 33
						}
						elapsed = float64(d) / 90000
					} else {
						elapsed = time.Since(wallStart).Seconds()
					}
					if len(cur) == 0 {
						startSeg()
					} else if elapsed >= hlsTargetSec {
						flush(lastPCR)
						startSeg()
					}
				}
				if len(cur) == 0 && pmt.video != nil {
					continue // wait for the first keyframe
				}
				if len(cur) == 0 {
					startSeg()
				}
				cur = append(cur, p...)
				// audio-only (radio): cut by time
				if pmt.video == nil && time.Since(wallStart).Seconds() >= hlsTargetSec*2 {
					flush(lastPCR)
				}
			}
			carry = append(carry[:0], data[i:]...)
		}
		if err != nil {
			if err == io.EOF {
				flush(lastPCR)
				return nil
			}
			return err
		}
	}
}

func (h *hlsSession) playlist() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var sb strings.Builder
	first := 0
	if len(h.segs) > 0 {
		first = h.segs[0].seq
	}
	fmt.Fprintf(&sb, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:%d\n", int(h.maxDur+0.999), first)
	for _, s := range h.segs {
		fmt.Fprintf(&sb, "#EXTINF:%.3f,\n%d.ts\n", s.dur, s.seq)
	}
	if h.done {
		sb.WriteString("#EXT-X-ENDLIST\n")
	}
	return sb.String()
}

// waitSegments blocks until at least n segments exist (or the session ends).
func (h *hlsSession) waitSegments(ctx context.Context, n int) {
	stop := context.AfterFunc(ctx, func() {
		h.mu.Lock()
		h.cond.Broadcast()
		h.mu.Unlock()
	})
	defer stop()
	h.mu.Lock()
	for len(h.segs) < n && !h.done && ctx.Err() == nil {
		h.cond.Wait()
	}
	h.mu.Unlock()
}

func (h *hlsSession) segment(ctx context.Context, seq int) *hlsSegment {
	stop := context.AfterFunc(ctx, func() {
		h.mu.Lock()
		h.cond.Broadcast()
		h.mu.Unlock()
	})
	defer stop()
	h.mu.Lock()
	defer h.mu.Unlock()
	for ctx.Err() == nil {
		for _, s := range h.segs {
			if s.seq == seq {
				return s
			}
		}
		if h.done || seq < h.nextSeq-hlsKeep || seq > h.nextSeq+2 {
			return nil
		}
		h.cond.Wait()
	}
	return nil
}

// ---------------------------------------------------------------- manager

type hlsManager struct {
	mu       sync.Mutex
	sessions map[string]*hlsSession
}

var hls = &hlsManager{sessions: map[string]*hlsSession{}}

func init() {
	go func() {
		for range time.Tick(5 * time.Second) {
			hls.reap()
		}
	}()
}

func (m *hlsManager) reap() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		s.mu.Lock()
		idle := time.Since(s.lastUse)
		s.mu.Unlock()
		if idle > hlsIdle {
			s.cancel()
			delete(m.sessions, id)
		}
	}
}

func (m *hlsManager) close(id string) {
	m.mu.Lock()
	if s := m.sessions[id]; s != nil {
		s.cancel()
		delete(m.sessions, id)
	}
	m.mu.Unlock()
}

var sidRE = regexp.MustCompile(`^[A-Za-z0-9_-]{6,40}$`)

func (s *Server) hlsRoutes() {
	s.mux.HandleFunc("GET /api/hls/{sid}/index.m3u8", s.handleHLSPlaylist)
	s.mux.HandleFunc("GET /api/hls/{sid}/{seg}", s.handleHLSSegment)
	s.mux.HandleFunc("DELETE /api/hls/{sid}", func(w http.ResponseWriter, r *http.Request) {
		hls.close(r.PathValue("sid"))
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) handleHLSPlaylist(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("sid")
	q := r.URL.Query()
	ref, mode := q.Get("ref"), q.Get("mode")
	if mode == "" || mode == "auto" {
		mode = s.Cfg.Stream.Mode
	}
	audio, _ := strconv.Atoi(q.Get("audio"))
	if !sidRE.MatchString(sid) || (ref == "" && !s.Cfg.Mock) {
		http.Error(w, "bad request", 400)
		return
	}

	hls.mu.Lock()
	sess := hls.sessions[sid]
	if sess != nil && (sess.ref != ref || sess.mode != mode || sess.audio != audio) {
		sess.cancel()
		delete(hls.sessions, sid)
		sess = nil
	}
	if sess == nil {
		if len(hls.sessions) >= hlsMaxSession {
			hls.mu.Unlock()
			http.Error(w, "zu viele gleichzeitige Streams", http.StatusServiceUnavailable)
			return
		}
		sess = newHLSSession(sid, ref, mode, audio)
		ctx, cancel := context.WithCancel(context.Background())
		sess.cancel = cancel
		hls.sessions[sid] = sess
		go func() {
			src, err := s.openLive(ctx, r, ref, mode, audio)
			if err != nil {
				log.Printf("hls %s: %v", sid, err)
				sess.finish(err)
				return
			}
			defer src.Close()
			err = sess.run(src)
			if err != nil && ctx.Err() == nil {
				log.Printf("hls %s: %v", sid, err)
			}
			sess.finish(err)
		}()
	}
	hls.mu.Unlock()
	sess.touch()

	// the first playlist waits for three segments (players refuse to start a
	// live playlist shorter than three target durations) so playback starts smoothly
	c, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	sess.waitSegments(c, 3)
	cancel()
	sess.mu.Lock()
	empty, ferr := len(sess.segs) == 0, sess.err
	sess.mu.Unlock()
	if empty {
		msg := "Stream liefert keine Daten"
		if ferr != nil {
			msg = ferr.Error()
		}
		hls.close(sid)
		http.Error(w, msg, http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, sess.playlist())
}

func (s *Server) handleHLSSegment(w http.ResponseWriter, r *http.Request) {
	hls.mu.Lock()
	sess := hls.sessions[r.PathValue("sid")]
	hls.mu.Unlock()
	name := r.PathValue("seg")
	if sess == nil || !strings.HasSuffix(name, ".ts") {
		http.NotFound(w, r)
		return
	}
	seq, err := strconv.Atoi(strings.TrimSuffix(name, ".ts"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sess.touch()
	c, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	seg := sess.segment(c, seq)
	cancel()
	if seg == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "max-age=60")
	w.Header().Set("Content-Length", strconv.Itoa(len(seg.data)))
	w.Write(seg.data)
}

// ---------------------------------------------------------------- sources

type cmdReader struct {
	io.ReadCloser
	cmd *exec.Cmd
}

func (c cmdReader) Close() error {
	c.ReadCloser.Close()
	if c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
	return c.cmd.Wait()
}

func startFFmpeg(ctx context.Context, bin string, args []string) (io.ReadCloser, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = &logWriter{prefix: "ffmpeg: "}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmdReader{out, cmd}, nil
}

func ffmpegRemuxArgs(input string, audio int, bitrate string) []string {
	if bitrate == "" {
		bitrate = "192k"
	}
	return []string{"-hide_banner", "-loglevel", "error", "-fflags", "+genpts+discardcorrupt",
		"-analyzeduration", "1500000", "-probesize", "2500000", "-i", input,
		"-map", "0:v:0?", "-map", fmt.Sprintf("0:a:%d?", audio), "-sn",
		"-c:v", "copy", "-c:a", "aac", "-b:a", bitrate, "-ac", "2",
		"-f", "mpegts", "-mpegts_flags", "+resend_headers", "pipe:1"}
}

var mockArgs = []string{"-hide_banner", "-loglevel", "error", "-re",
	"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=25",
	"-f", "lavfi", "-i", "sine=frequency=330:sample_rate=48000",
	"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-g", "25", "-pix_fmt", "yuv420p",
	"-c:a", "aac", "-b:a", "128k", "-f", "mpegts", "pipe:1"}

// openLive opens the live transport stream of a service for the given mode.
func (s *Server) openLive(ctx context.Context, r *http.Request, ref, mode string, audio int) (io.ReadCloser, error) {
	if s.Cfg.Mock {
		bin, err := exec.LookPath(s.Cfg.Stream.FFmpegPath)
		if err != nil {
			return nil, errors.New("Demo-Modus: ffmpeg fehlt")
		}
		return startFFmpeg(ctx, bin, mockArgs)
	}
	port := s.Cfg.Stream.Port
	if mode == "transcode" {
		port = s.Cfg.Stream.TranscodePort
	}
	up := s.upstream(ref, port)
	switch mode {
	case "ffmpeg":
		bin, err := exec.LookPath(s.Cfg.Stream.FFmpegPath)
		if err != nil {
			return nil, errors.New("ffmpeg ist nicht installiert")
		}
		return startFFmpeg(ctx, bin, ffmpegRemuxArgs(up, audio, s.Cfg.Stream.AudioBitrate))
	case "external":
		up = strings.NewReplacer("{url}", url.QueryEscape(s.reachable(r, up)), "{ref}", url.QueryEscape(ref)).Replace(s.Cfg.Stream.ExternalURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, up, nil)
	if err != nil {
		return nil, err
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("Stream: HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}
