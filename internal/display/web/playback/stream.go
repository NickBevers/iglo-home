package playback

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/NickBevers/iglo-home/internal/mpv"
)

// sourceClient verifies the prepared origin and keeps service credentials in
// Go. FFmpeg only receives an opaque loopback URL and cannot send the
// upstream Authorization header anywhere.
func sourceClient(request mpv.Request) (*http.Client, error) {
	if !strings.HasPrefix(request.Source, "http://") && !strings.HasPrefix(request.Source, "https://") {
		return nil, nil
	}
	target, err := url.Parse(request.Source)
	if err != nil || target.Host == "" || target.User != nil {
		return nil, errors.New("Invalid video stream address.")
	}
	if strings.HasSuffix(strings.ToLower(target.Path), ".m3u8") {
		return nil, errors.New("This browser preview requires a direct video stream.")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if request.TLSCAFile != "" {
		pem, err := os.ReadFile(request.TLSCAFile)
		if err != nil {
			return nil, errors.New("Could not read the video service certificate.")
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("Invalid video service certificate.")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
	}
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}, nil
}

func (p *Player) source(w http.ResponseWriter, r *http.Request) {
	s := p.current()
	if s == nil || s.sourceKey != r.PathValue("key") {
		http.NotFound(w, r)
		return
	}
	if s.client == nil {
		f, err := os.Open(s.request.Source)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	defer cancel()
	upstream, err := http.NewRequestWithContext(ctx, r.Method, s.request.Source, nil)
	if err != nil {
		http.Error(w, "Invalid source", http.StatusBadGateway)
		return
	}
	upstream.Header = s.request.Headers.Clone()
	if upstream.Header == nil {
		upstream.Header = make(http.Header)
	}
	upstream.Header.Set("Accept-Encoding", "identity")
	if value := r.Header.Get("Range"); value != "" {
		upstream.Header.Set("Range", value)
	}
	response, err := s.client.Do(upstream)
	if err != nil {
		http.Error(w, "Video source unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		for _, name := range []string{"Accept-Ranges", "Content-Type", "Content-Length", "Content-Range"} {
			if value := response.Header.Get(name); value != "" {
				w.Header().Set(name, value)
			}
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	default:
		http.Error(w, "Video source unavailable", http.StatusBadGateway)
	}
}

func (p *Player) stream(w http.ResponseWriter, r *http.Request) {
	s := p.current()
	if s == nil || s.id != r.PathValue("id") {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "none")
		return
	}
	tab := r.URL.Query().Get("tab")
	if tab == "" || len(tab) > 64 {
		http.Error(w, "Missing browser tab", http.StatusBadRequest)
		return
	}
	s.owner.CompareAndSwap(nil, &tab)
	if !s.isOwner(tab) {
		http.Error(w, "Video is already playing in another tab", http.StatusConflict)
		return
	}
	position := s.request.Start.Seconds()
	if value := r.URL.Query().Get("start"); value != "" {
		var err error
		position, err = strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(position) || math.IsInf(position, 0) || position < s.request.From.Seconds() || position > 7*24*60*60 {
			http.Error(w, "Invalid seek position", http.StatusBadRequest)
			return
		}
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	defer cancel()
	s.stream.Lock()
	defer s.stream.Unlock()
	if ctx.Err() != nil {
		return
	}

	// FFmpeg 9.0.1 on 2026-12-15. Encode one browser-compatible 720p
	// stream, paced to keep the preview from converting the whole title.
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin",
		"-ss", strconv.FormatFloat(position, 'f', 3, 64),
		"-protocol_whitelist", "http,tcp", "-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,mpegts,avi", "-readrate", "2",
		"-i", p.origin + "/media/source/" + s.sourceKey}
	if end := s.request.End.Seconds(); end > 0 {
		if position >= end {
			http.Error(w, "Seek is past the end of the video", http.StatusBadRequest)
			return
		}
		args = append(args, "-t", strconv.FormatFloat(end-position, 'f', 3, 64))
	}
	audio := "0:a:0?"
	if s.request.Tracks != nil && s.request.Tracks.AudioOrder != nil {
		audio = "0:a:" + strconv.Itoa(*s.request.Tracks.AudioOrder) + "?"
	}
	args = append(args, "-map", "0:v:0", "-map", audio, "-sn", "-dn",
		"-vf", "scale=w='min(1280,iw)':h='min(720,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2,format=yuv420p",
		"-c:v", "libx264", "-threads", "4", "-preset", "ultrafast", "-crf", "24", "-g", "48",
		"-force_key_frames", "expr:gte(t,n_forced*1)",
		"-c:a", "aac", "-ac", "2", "-b:a", "128k",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof", "-frag_duration", "1000000",
		"-f", "mp4", "pipe:1")
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	output, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		http.Error(w, "Could not start FFmpeg", http.StatusBadGateway)
		return
	}
	defer cmd.Wait()
	defer cancel()
	buffer := make([]byte, 32<<10)
	n, _ := output.Read(buffer)
	if n == 0 {
		http.Error(w, "FFmpeg could not read this stream", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Accept-Ranges", "none")
	if _, err := w.Write(buffer[:n]); err != nil {
		return
	}
	controller := http.NewResponseController(w)
	if controller.Flush() != nil {
		return
	}
	_, _ = io.Copy(w, output)
}
