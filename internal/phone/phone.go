// Package phone serves the embedded TV remote.
package phone

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/input"
)

//go:embed shell/* remote/*
var assets embed.FS

var page = template.Must(template.ParseFS(assets, "shell/index.html", "remote/remote.html"))

const (
	maxRequestBytes = 2048
	maxTextRunes    = 200
	actionTimeout   = 250 * time.Millisecond
	musicTimeout    = 4 * time.Second
)

// Config connects the phone to the TV input stream and music player.
// AccessKey is optional and is separate from all media service credentials.
type Config struct {
	Actions     chan<- input.Action
	AccessKey   string
	MusicURL    string
	MusicState  func(context.Context) (MusicState, error)
	MusicAction func(context.Context, input.Kind) error
}

// MusicState is the information the phone can show about the player's queue.
type MusicState struct {
	State    string  `json:"state"`
	Track    *Track  `json:"track"`
	Position float64 `json:"position"`
	Queue    []Track `json:"queue"`
	Index    int     `json:"index"`
}

// Track is a display-only track description, with duration in seconds.
type Track struct {
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"`
}

type remoteRequest struct {
	Kind   input.Kind `json:"kind"`
	Text   string     `json:"text,omitempty"`
	Repeat bool       `json:"repeat,omitempty"`
}

type server struct {
	config    Config
	key       [sha256.Size]byte
	protected bool
	musicURL  *url.URL
}

// New serves a phone page at /. It can also be mounted with http.StripPrefix.
func New(config Config) http.Handler {
	s := server{
		key:       sha256.Sum256([]byte(config.AccessKey)),
		protected: config.AccessKey != "",
		musicURL:  parseMusicURL(config.MusicURL),
	}
	// The long-lived handler only needs the digest.
	config.AccessKey = ""
	s.config = config

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.renderPage)
	mux.HandleFunc("GET /shell/phone.css", static("shell/phone.css", "text/css"))
	mux.HandleFunc("GET /shell/phone.js", static("shell/phone.js", "text/javascript"))
	mux.HandleFunc("GET /remote/remote.css", static("remote/remote.css", "text/css"))
	mux.HandleFunc("GET /remote/remote.js", static("remote/remote.js", "text/javascript"))
	mux.HandleFunc("GET /api/info", s.api(false, s.info))
	mux.HandleFunc("GET /api/music", s.api(false, s.music))
	mux.HandleFunc("POST /api/action", s.api(true, s.action))
	mux.HandleFunc("POST /api/music/action", s.api(true, s.musicAction))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

func (s server) renderPage(w http.ResponseWriter, r *http.Request) {
	var html bytes.Buffer
	data := struct{ MusicURL string }{s.musicLink(r.Host)}
	if err := page.ExecuteTemplate(&html, "index.html", data); err != nil {
		http.Error(w, "Remote is unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(html.Bytes())
}

func parseMusicURL(raw string) *url.URL {
	target, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || target.Hostname() == "" || (target.Scheme != "http" && target.Scheme != "https") ||
		target.User != nil || target.RawQuery != "" || target.ForceQuery || target.Fragment != "" {
		return nil
	}
	return target
}

func (s server) musicLink(requestHost string) string {
	if s.musicURL == nil {
		return ""
	}
	target := *s.musicURL
	configuredHost := target.Hostname()
	if strings.EqualFold(strings.TrimSuffix(configuredHost, "."), "localhost") || net.ParseIP(configuredHost).IsLoopback() {
		// The player and remote run on the Pi. From a phone, loopback would
		// connect to the phone itself, so use the host from the remote URL.
		host := (&url.URL{Host: requestHost}).Hostname()
		if host == "" {
			return ""
		}
		target.Host = strings.TrimSuffix(net.JoinHostPort(host, target.Port()), ":")
	}
	if target.Path != "" && !strings.HasSuffix(target.Path, "/") {
		target.Path += "/"
		if target.RawPath != "" {
			target.RawPath += "/"
		}
	}
	return target.String()
}

func static(path, contentType string) http.HandlerFunc {
	data, err := assets.ReadFile(path)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType+"; charset=utf-8")
		_, _ = w.Write(data)
	}
}

func (s server) api(mutation bool, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.authorized(r) {
			fail(w, http.StatusUnauthorized, "Enter the phone access key")
			return
		}
		if mutation && r.Header.Get("X-Iglo-Request") != "1" {
			fail(w, http.StatusForbidden, "Missing request header")
			return
		}
		handler(w, r)
	}
}

func (s server) authorized(r *http.Request) bool {
	if !s.protected {
		return true
	}

	scheme, key, present := strings.Cut(r.Header.Get("Authorization"), " ")
	if !present || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	hash := sha256.Sum256([]byte(key))
	return subtle.ConstantTimeCompare(hash[:], s.key[:]) == 1
}

func (s server) info(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		Remote bool `json:"remote"`
		Music  bool `json:"music"`
		Player bool `json:"player"`
	}{
		Remote: s.config.Actions != nil,
		Music:  s.config.MusicState != nil,
		Player: s.config.MusicAction != nil,
	})
}

func (s server) action(w http.ResponseWriter, r *http.Request) {
	request, ok := readAction(w, r)
	if !ok {
		return
	}
	if !validAction(request) {
		fail(w, http.StatusBadRequest, "Invalid remote action")
		return
	}
	if s.config.Actions == nil {
		fail(w, http.StatusServiceUnavailable, "TV remote is unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), actionTimeout)
	defer cancel()
	select {
	case s.config.Actions <- input.Action{Kind: request.Kind, Text: request.Text, Repeat: request.Repeat}.Now():
		w.WriteHeader(http.StatusNoContent)
	case <-ctx.Done():
		fail(w, http.StatusServiceUnavailable, "TV is busy. Try again.")
	}
}

func validAction(request remoteRequest) bool {
	switch request.Kind {
	case input.Up, input.Down, input.Left, input.Right, input.OK, input.Back, input.Home, input.Menu,
		input.PlayPause, input.Previous, input.Next, input.Stop:
		return request.Text == ""
	case input.Text:
		return strings.TrimSpace(request.Text) != "" && utf8.RuneCountInString(request.Text) <= maxTextRunes &&
			strings.IndexFunc(request.Text, unicode.IsControl) == -1
	default:
		return false
	}
}

func (s server) music(w http.ResponseWriter, r *http.Request) {
	if s.config.MusicState == nil {
		fail(w, http.StatusServiceUnavailable, "Music service is unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), musicTimeout)
	defer cancel()
	state, err := s.config.MusicState(ctx)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "Could not read the music player")
		return
	}
	switch state.State {
	case "paused", "playing", "loading", "stopped":
	default:
		state.State = "stopped"
	}
	state.Position = finiteSeconds(state.Position)
	state.Queue = append([]Track{}, state.Queue...)
	for i := range state.Queue {
		state.Queue[i].Duration = finiteSeconds(state.Queue[i].Duration)
	}
	if state.Track != nil {
		track := *state.Track
		track.Duration = finiteSeconds(track.Duration)
		state.Track = &track
	}
	writeJSON(w, http.StatusOK, state)
}

func finiteSeconds(seconds float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0
	}
	return seconds
}

func (s server) musicAction(w http.ResponseWriter, r *http.Request) {
	request, ok := readAction(w, r)
	if !ok {
		return
	}
	if !playerAction(request.Kind) || request.Text != "" {
		fail(w, http.StatusBadRequest, "Invalid music action")
		return
	}
	if s.config.MusicAction == nil {
		fail(w, http.StatusServiceUnavailable, "Music controls are unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), musicTimeout)
	defer cancel()
	if err := s.config.MusicAction(ctx, request.Kind); err != nil {
		fail(w, http.StatusServiceUnavailable, "The music player did not respond")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func playerAction(kind input.Kind) bool {
	switch kind {
	case input.PlayPause, input.Previous, input.Next, input.Stop:
		return true
	default:
		return false
	}
}

func readAction(w http.ResponseWriter, r *http.Request) (remoteRequest, bool) {
	var action remoteRequest
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "Expected JSON")
		return action, false
	}
	body := http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&action)
	if err == nil {
		var extra json.RawMessage
		err = decoder.Decode(&extra)
		if errors.Is(err, io.EOF) {
			return action, true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		fail(w, http.StatusRequestEntityTooLarge, "Request is too large")
	} else {
		fail(w, http.StatusBadRequest, "Invalid request")
	}
	return remoteRequest{}, false
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
