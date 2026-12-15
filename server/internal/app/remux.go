package app

import (
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
)

// RemuxHandler is the "external transcoder" mode (nextwebif -remux), meant to
// run in a Docker container on a stronger machine:
//
//	GET /remux?url=<upstream>&video=copy|h264&height=720&abr=192k
//
// Audio is always converted to AAC stereo; video is copied unless video=h264.
func RemuxHandler(ffmpeg string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /remux", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		src := q.Get("url")
		u, err := url.Parse(src)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			http.Error(w, "url muss http(s) sein", 400)
			return
		}
		abr := q.Get("abr")
		if abr == "" {
			abr = "192k"
		}
		args := []string{"-hide_banner", "-loglevel", "error", "-fflags", "+genpts+discardcorrupt",
			"-analyzeduration", "2000000", "-probesize", "3000000", "-i", src,
			"-map", "0:v:0?", "-map", "0:a:" + strconv.Itoa(atoi(q.Get("audio"))) + "?", "-sn"}
		if q.Get("video") == "h264" {
			h := atoi(q.Get("height"))
			if h == 0 {
				h = 720
			}
			args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency", "-crf", "23",
				"-vf", "yadif=0:-1:1,scale=-2:"+strconv.Itoa(h), "-g", "50", "-pix_fmt", "yuv420p")
		} else {
			args = append(args, "-c:v", "copy")
		}
		args = append(args, "-c:a", "aac", "-b:a", abr, "-ac", "2", "-f", "mpegts", "-mpegts_flags", "+resend_headers", "pipe:1")
		bin, err := exec.LookPath(ffmpeg)
		if err != nil {
			http.Error(w, "ffmpeg nicht gefunden", 500)
			return
		}
		(&Server{}).runFFmpeg(w, r, bin, args)
	})
	return mux
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
