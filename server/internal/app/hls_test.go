package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestHLSSegmenter cuts a DVB-like transport stream (MPEG-2 video, MP2 +
// AC-3 audio) and checks keyframe-aligned segments with a rewritten PMT.
func TestHLSSegmenter(t *testing.T) {
	src := os.Getenv("NW_TEST_TS")
	if src == "" {
		ff, err := exec.LookPath("ffmpeg")
		if err != nil {
			t.Skip("ffmpeg not installed")
		}
		src = filepath.Join(t.TempDir(), "in.ts")
		cmd := exec.Command(ff, "-hide_banner", "-loglevel", "error", "-y",
			"-f", "lavfi", "-i", "testsrc2=size=320x240:rate=25",
			"-f", "lavfi", "-i", "sine=f=440:sample_rate=48000",
			"-f", "lavfi", "-i", "sine=f=880:sample_rate=48000",
			"-t", "9", "-map", "0", "-map", "1", "-map", "2",
			"-c:v", "mpeg2video", "-g", "12", "-c:a:0", "mp2", "-c:a:1", "ac3",
			"-f", "mpegts", src)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("ffmpeg: %v %s", err, out)
		}
	}
	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := newHLSSession("t", "ref", "direct", 0)
	if err := h.run(f); err != nil {
		t.Fatal(err)
	}
	if len(h.segs) < 3 {
		t.Fatalf("want ≥3 segments, got %d", len(h.segs))
	}
	for _, s := range h.segs[:len(h.segs)-1] {
		if s.dur < 0.4 || s.dur > 3.5 {
			t.Errorf("segment %d: duration %.2f", s.seq, s.dur)
		}
		if len(s.data)%tsPacket != 0 || tsPID(s.data) != 0 {
			t.Fatalf("segment %d does not start with PAT", s.seq)
		}
		pmt := s.data[tsPacket : 2*tsPacket]
		sec := tsSection(pmt)
		pi, err := parsePMT(sec)
		if err != nil {
			t.Fatal(err)
		}
		if got := mpegCRC32(sec); got != 0 {
			t.Fatalf("PMT CRC invalid (%08x)", got)
		}
		if pi.video == nil || len(pi.audios) != 1 || pi.audios[0].audioRank() != 1 {
			t.Fatalf("PMT should hold video + AC-3, got %+v", pi)
		}
	}
	if p := h.playlist(); len(p) == 0 {
		t.Fatal("empty playlist")
	}
}

func TestMPEGCRC(t *testing.T) {
	// PAT with program 1 → PMT 0x1000, CRC from a real stream
	pat := []byte{0x00, 0xb0, 0x0d, 0x00, 0x01, 0xc1, 0x00, 0x00, 0x00, 0x01, 0xf0, 0x00, 0x2a, 0xb1, 0x04, 0xb2}
	if mpegCRC32(pat) != 0 {
		t.Fatal("crc mismatch")
	}
}
