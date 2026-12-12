package iglovideo

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

// testdata/v1 is a copy of docs/video/fixtures from Iglo-OS at commit
// 859d21d (feat-video-slice, 2026-12-11). playback-film-hdr and
// playback-episode-13 come from the feat-video-install working tree on
// 2026-12-11, with the frame rate and colour fields.

const testToken = "<fake-device-token>"

type testCA struct {
	rootFile    string
	fingerprint string
	leaf        tls.Certificate
}

// newCA makes a root and a leaf that names only video.iglo.local, so a
// connection that verifies the dialled IP instead of the name fails.
func newCA(t *testing.T) testCA {
	t.Helper()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Iglo test root"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, root, root, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	root, _ = x509.ParseCertificate(rootDER)
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "video.iglo.local"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"video.iglo.local"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, rootKey)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "root.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER}), 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(rootDER)
	return testCA{
		rootFile: path, fingerprint: hex.EncodeToString(sum[:]),
		leaf: tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey},
	}
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "v1", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fakeService serves fixture files over HTTPS like iglo-video does. Each
// route maps to a handler. It records every request.
type fakeService struct {
	t        *testing.T
	server   *httptest.Server
	ca       testCA
	mu       sync.Mutex
	routes   map[string]http.HandlerFunc
	requests []*http.Request
	bodies   []string
}

func newService(t *testing.T) *fakeService {
	t.Helper()
	s := &fakeService{t: t, ca: newCA(t), routes: make(map[string]http.HandlerFunc)}
	s.server = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.server.TLS = &tls.Config{Certificates: []tls.Certificate{s.ca.leaf}}
	// The wrong root test fails a handshake on purpose.
	s.server.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.server.StartTLS()
	t.Cleanup(s.server.Close)
	return s
}

func (s *fakeService) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, r)
	s.bodies = append(s.bodies, string(body))
	handler := s.routes[r.Method+" "+r.URL.Path]
	s.mu.Unlock()
	if r.TLS == nil || r.TLS.ServerName != "video.iglo.local" || !strings.HasPrefix(r.Host, "video.iglo.local:") {
		s.t.Errorf("request to %s used SNI %q and Host %q", r.URL.Path, r.TLS.ServerName, r.Host)
	}
	if strings.Contains(r.URL.RawQuery, "token") || strings.Contains(r.URL.String(), testToken) {
		s.t.Errorf("credential in URL %s", r.URL)
	}
	if handler == nil {
		s.t.Errorf("unexpected request %s %s", r.Method, r.URL)
		http.NotFound(w, r)
		return
	}
	handler(w, r)
}

func (s *fakeService) handle(route string, handler http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[route] = handler
}

func (s *fakeService) json(route string, status int, name string) {
	data := fixture(s.t, name)
	s.handle(route, func(w http.ResponseWriter, r *http.Request) {
		send(w, status, data)
	})
}

func send(w http.ResponseWriter, status int, data []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func (s *fakeService) bodiesFor(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var bodies []string
	for i, r := range s.requests {
		if r.URL.Path == path {
			bodies = append(bodies, s.bodies[i])
		}
	}
	return bodies
}

func (s *fakeService) client(t *testing.T) *Client {
	t.Helper()
	client, err := New(Options{
		Address: s.server.Listener.Addr().String(), RootFile: s.ca.rootFile, RootSHA256: s.ca.fingerprint,
		SessionPath: filepath.Join(t.TempDir(), "state", "iglo-video-session.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// signedIn saves a credential for the service and loads it.
func (s *fakeService) signedIn(t *testing.T) *Client {
	t.Helper()
	client := s.client(t)
	if err := StoreSession(client.opts.SessionPath, Session{Server: client.Server(), Token: testToken}); err != nil {
		t.Fatal(err)
	}
	if ok, err := client.Resume(); !ok || err != nil {
		t.Fatalf("resume = %v, %v", ok, err)
	}
	return client
}

func TestRootMustMatchFingerprint(t *testing.T) {
	ca := newCA(t)
	options := Options{Address: "127.0.0.1:8791", RootFile: ca.rootFile, SessionPath: filepath.Join(t.TempDir(), "s")}
	for _, fingerprint := range []string{"", strings.Repeat("0", 64), ca.fingerprint[:62]} {
		options.RootSHA256 = fingerprint
		if _, err := New(options); err == nil {
			t.Fatalf("fingerprint %q was accepted", fingerprint)
		}
	}
	// Colons and upper case are fine.
	var spaced []string
	for i := 0; i < len(ca.fingerprint); i += 2 {
		spaced = append(spaced, strings.ToUpper(ca.fingerprint[i:i+2]))
	}
	options.RootSHA256 = strings.Join(spaced, ":")
	if _, err := New(options); err != nil {
		t.Fatal(err)
	}
	options.Address = "video.iglo.local:8791"
	if _, err := New(options); err == nil {
		t.Fatal("a host name was accepted as the address")
	}
}

func TestOnlyThePinnedRootIsTrusted(t *testing.T) {
	service := newService(t)
	service.json("GET /api/v1/libraries", 200, "libraries")
	other := newCA(t)
	client, err := New(Options{
		Address: service.server.Listener.Addr().String(), RootFile: other.rootFile, RootSHA256: other.fingerprint,
		SessionPath: filepath.Join(t.TempDir(), "s.json"),
	})
	if err != nil {
		t.Fatal(err)
	}
	client.token = testToken
	if _, err := client.Libraries(context.Background()); !errors.Is(err, errUnreachable) {
		t.Fatalf("a different root connected: %v", err)
	}
	client = service.signedIn(t)
	if _, err := client.Libraries(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestPairingSavesTheCredential(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/pairing/start", 201, "pairing-start")
	var polls int
	service.handle("POST /api/v1/pairing/poll", func(w http.ResponseWriter, r *http.Request) {
		polls++
		if polls == 1 {
			send(w, 200, fixture(t, "pairing-pending"))
			return
		}
		send(w, 200, fixture(t, "pairing-approved"))
	})
	service.json("POST /api/v1/pairing/exchange", 200, "pairing-exchange")
	service.handle("GET /api/v1/libraries", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			send(w, 401, fixture(t, "error-unauthorized"))
			return
		}
		send(w, 200, fixture(t, "libraries"))
	})
	client := service.client(t)
	provider := &Provider{Client: client}
	ctx := context.Background()
	if _, err := provider.Catalog(ctx); !errors.Is(err, video.ErrSignedOut) {
		t.Fatalf("catalog before pairing = %v", err)
	}
	signIn, err := provider.BeginSignIn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if signIn.Code != "123456" || signIn.PollAfter != 2*time.Second || !strings.Contains(signIn.Title, "Iglo Video") {
		t.Fatalf("sign in = %+v", signIn)
	}
	if done, err := provider.FinishSignIn(ctx, signIn); done || err != nil {
		t.Fatalf("pending poll = %v, %v", done, err)
	}
	if done, err := provider.FinishSignIn(ctx, signIn); !done || err != nil {
		t.Fatalf("approved poll = %v, %v", done, err)
	}
	for _, body := range append(service.bodiesFor("/api/v1/pairing/poll"), service.bodiesFor("/api/v1/pairing/exchange")...) {
		var got proof
		if err := json.Unmarshal([]byte(body), &got); err != nil || got != (proof{"pg_Z8x3", "<fake-pairing-secret>"}) {
			t.Fatalf("proof body %s", body)
		}
	}
	if body := service.bodiesFor("/api/v1/pairing/start"); len(body) != 1 || body[0] != `{"device_label":"Iglo Home TV"}` {
		t.Fatalf("start body %v", body)
	}
	info, err := os.Stat(client.opts.SessionPath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("session file %v, %v", info, err)
	}
	saved, err := LoadSession(client.opts.SessionPath)
	if err != nil || saved.Token != testToken || saved.DeviceID != "dv_d9Y8" || saved.Server != client.Server() {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	// A fresh client for the same service picks the saved credential up.
	fresh := service.client(t)
	fresh.opts.SessionPath = client.opts.SessionPath
	catalog, err := (&Provider{Client: fresh}).Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	libraries, err := catalog.Libraries(ctx)
	if err != nil || len(libraries) != 4 || libraries[2].Name != "Movies" {
		t.Fatalf("libraries %+v, %v", libraries, err)
	}
}

func TestExpiredPairingStartsAgain(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/pairing/poll", 410, "error-pairing-expired")
	provider := &Provider{Client: service.client(t)}
	_, err := provider.FinishSignIn(context.Background(), video.SignIn{Secret: Pairing{ID: "pg_Z8x3", Secret: "s"}})
	if !errors.Is(err, video.ErrSignedOut) {
		t.Fatalf("expired pairing = %v", err)
	}
}

func TestRevokedDeviceReturnsToPairing(t *testing.T) {
	service := newService(t)
	service.json("GET /api/v1/libraries", 401, "error-device-revoked")
	client := service.signedIn(t)
	_, err := client.Libraries(context.Background())
	if !errors.Is(err, video.ErrSignedOut) || err.Error() != "This device was revoked." {
		t.Fatalf("revoked = %v", err)
	}
	if _, err := os.Stat(client.opts.SessionPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the rejected credential was kept: %v", err)
	}
	if _, err := (&Provider{Client: client}).Catalog(context.Background()); !errors.Is(err, video.ErrSignedOut) {
		t.Fatalf("catalog after revocation = %v", err)
	}
}

func TestStatesMapToScreens(t *testing.T) {
	service := newService(t)
	service.json("GET /api/v1/continue-watching", 503, "error-library-unavailable")
	service.json("GET /api/v1/next-up", 200, "browse-scanning")
	service.json("GET /api/v1/items/it_P6w4", 503, "error-scan-in-progress")
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	ctx := context.Background()

	_, err := catalog.ContinueWatching(ctx, "", 10)
	var failure *Error
	if !errors.Is(err, video.ErrUnavailable) || !errors.As(err, &failure) || failure.Reason != "mount_missing" ||
		err.Error() != "The Videos share is not mounted." {
		t.Fatalf("unavailable = %v", err)
	}
	page, err := catalog.NextUp(ctx, "", 10)
	if err != nil || !page.Scanning || len(page.Items) != 0 || page.Next != "" {
		t.Fatalf("scanning = %+v, %v", page, err)
	}
	if _, err := catalog.Item(ctx, "it_P6w4"); err == nil || errors.Is(err, video.ErrUnavailable) || errors.Is(err, video.ErrSignedOut) {
		t.Fatalf("scan in progress = %v", err)
	}

	service.server.Close()
	if _, err := catalog.NextUp(ctx, "", 10); !errors.Is(err, errUnreachable) {
		t.Fatalf("disconnected = %v", err)
	}
}

func TestCursorPaging(t *testing.T) {
	service := newService(t)
	var queries []string
	expired := true
	service.handle("GET /api/v1/libraries/lb_N7m2/browse", func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		switch r.URL.Query().Get("cursor") {
		case "":
			w.Header().Set("ETag", `"lr_D4n2"`)
			if r.Header.Get("If-None-Match") == `"lr_D4n2"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			send(w, 200, fixture(t, "browse-page-1"))
		case "cu_H9rMT6":
			if expired {
				expired = false
				send(w, 410, fixture(t, "error-cursor-expired"))
				return
			}
			send(w, 200, fixture(t, "browse-page-2"))
		default:
			send(w, 400, fixture(t, "error-invalid-cursor"))
		}
	})
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	ctx := context.Background()

	first, err := catalog.Browse(ctx, "lb_N7m2", "", 1)
	if err != nil || len(first.Items) != 1 || first.Next != "cu_H9rMT6" {
		t.Fatalf("page one = %+v, %v", first, err)
	}
	item := first.Items[0]
	if item.Title != "A Light Below" || item.Kind != video.Film || item.Year != 2024 || item.Resume != 13*time.Minute || item.Art != "ar_J6m9" {
		t.Fatalf("item = %+v", item)
	}
	// An expired cursor starts again at page one.
	again, err := catalog.Browse(ctx, "lb_N7m2", first.Next, 1)
	if err != nil || len(again.Items) != 1 || again.Items[0].ID != "it_P6w4" {
		t.Fatalf("restart = %+v, %v", again, err)
	}
	second, err := catalog.Browse(ctx, "lb_N7m2", first.Next, 1)
	if err != nil || !second.Scanning || second.Next != "" || second.Items[0].Title != "The Silent Orchard" {
		t.Fatalf("page two = %+v, %v", second, err)
	}
	want := []string{
		"limit=1&sort=title_asc",
		"cursor=cu_H9rMT6&limit=1&sort=title_asc",
		"limit=1&sort=title_asc",
		"cursor=cu_H9rMT6&limit=1&sort=title_asc",
	}
	if strings.Join(queries, " ") != strings.Join(want, " ") {
		t.Fatalf("queries %v", queries)
	}
}

func TestEpisodesAndArtwork(t *testing.T) {
	service := newService(t)
	service.json("GET /api/v1/seasons/it_D1h7/episodes", 200, "episodes")
	var widths []string
	service.handle("GET /api/v1/items/it_P6w4/artwork/primary", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("artwork without the device header")
		}
		widths = append(widths, r.URL.RawQuery)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg"))
	})
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	ctx := context.Background()
	page, err := catalog.Episodes(ctx, "it_N8a5", "it_D1h7", "", 40)
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("episodes %+v, %v", page, err)
	}
	episode := page.Items[0]
	if episode.Kind != video.Episode || episode.SeriesTitle != "Kite Observatory" || episode.Season != 2 || episode.Episode != 1 || !episode.Watched {
		t.Fatalf("episode %+v", episode)
	}
	for _, width := range []int{1, 160, 161, 300, 640, 900, 5000} {
		body, err := catalog.Artwork(ctx, video.Item{ID: "it_P6w4", Art: "ar_J6m9"}, video.Primary, width, width*3/2)
		if err != nil {
			t.Fatal(err)
		}
		body.Close()
	}
	want := "rev=ar_J6m9&width=160 rev=ar_J6m9&width=160 rev=ar_J6m9&width=320 rev=ar_J6m9&width=320 rev=ar_J6m9&width=640 rev=ar_J6m9&width=1280 rev=ar_J6m9&width=1280"
	if strings.Join(widths, " ") != want {
		t.Fatalf("artwork queries %v", widths)
	}
}

func TestPlaybackRequest(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/items/it_P6w4/playback-info", 200, "playback-film-hdr")
	service.json("POST /api/v1/items/it_R7z3/playback-info", 200, "playback-episode-13")
	service.json("POST /api/v1/items/it_F3c6/playback-info", 200, "playback-unsupported")
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	ctx := context.Background()
	origin := "https://" + service.server.Listener.Addr().String()

	film, err := catalog.Prepare(ctx, "it_P6w4", video.Languages{Audio: "fra,fr", Subtitles: "eng,en"})
	if err != nil {
		t.Fatal(err)
	}
	request := film.Request(13 * time.Minute)
	if request.Source != origin+"/api/v1/streams/st_H2s5" || request.TLSCAFile != client.RootFile() ||
		request.Headers.Get("Authorization") != "Bearer "+testToken || !request.HDR ||
		request.Start != 13*time.Minute || request.End != 2*time.Hour {
		t.Fatalf("film request %+v", request)
	}
	tracks := request.Tracks
	subtitle := origin + "/api/v1/subtitles/su_H4k2"
	if tracks == nil || tracks.AudioOrder == nil || *tracks.AudioOrder != 1 || tracks.SubtitleOrder != nil ||
		len(tracks.ExternalSubtitles) != 1 || tracks.ExternalSubtitles[0] != subtitle || tracks.SelectSubtitle != subtitle {
		t.Fatalf("film tracks %+v", tracks)
	}
	off, _ := catalog.Prepare(ctx, "it_P6w4", video.Languages{Subtitles: "off"})
	if request := off.Request(0); !request.SubtitlesDisabled || request.Tracks != nil {
		t.Fatalf("subtitles off %+v", request)
	}

	// Episode 13 sits from 24 to 48 minutes in a shared file.
	episode, err := catalog.Prepare(ctx, "it_R7z3", video.Languages{Audio: "jpn,ja"})
	if err != nil {
		t.Fatal(err)
	}
	request = episode.Request(time.Minute)
	if request.Start != 25*time.Minute || request.End != 48*time.Minute || request.HDR || *request.Tracks.AudioOrder != 0 {
		t.Fatalf("episode request %+v", request)
	}

	_, err = catalog.Prepare(ctx, "it_F3c6", video.Languages{})
	var unplayable *UnplayableError
	if !errors.As(err, &unplayable) || unplayable.Reason != "unsupported_container" || !strings.Contains(err.Error(), "container") {
		t.Fatalf("unsupported = %v", err)
	}
}

type progressEvent struct {
	Event
	raw string
}

func TestProgressOrderRetryAndSessionClosed(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/items/it_R7z3/playback-info", 200, "playback-episode-13")
	var mu sync.Mutex
	var events []progressEvent
	failNext := 0
	closeNext := false
	service.handle("POST /api/v1/items/it_R7z3/progress", func(w http.ResponseWriter, r *http.Request) {
		body := service.bodiesFor(r.URL.Path)
		raw := body[len(body)-1]
		var event Event
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		defer mu.Unlock()
		events = append(events, progressEvent{event, raw})
		if failNext > 0 {
			failNext--
			send(w, 503, fixture(t, "error-internal-error"))
			return
		}
		if closeNext && event.PlaySessionID == "ps_P2n8" {
			send(w, 409, fixture(t, "error-session-closed"))
			return
		}
		data, _ := json.Marshal(Ack{EventID: event.EventID, Applied: true, LastSequence: event.Sequence})
		send(w, 200, data)
	})
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	ctx := context.Background()
	playback, err := catalog.Prepare(ctx, "it_R7z3", video.Languages{})
	if err != nil {
		t.Fatal(err)
	}
	start := 24 * time.Minute
	report := func(kind video.ReportKind, at time.Duration, paused bool) error {
		return playback.Report(ctx, video.Report{Kind: kind, Position: start + at, Paused: paused})
	}
	if err := report(video.Start, 0, false); err != nil {
		t.Fatal(err)
	}
	// The service fails once. The progress stays queued and goes again,
	// unchanged, before the pause.
	mu.Lock()
	failNext = 1
	mu.Unlock()
	if err := report(video.Progress, 70*time.Second, false); err == nil {
		t.Fatal("a failed write reported success")
	}
	if err := report(video.Pause, 75*time.Second, true); err != nil {
		t.Fatal(err)
	}
	if err := report(video.Resume, 75*time.Second, false); err != nil {
		t.Fatal(err)
	}
	if err := report(video.Seek, 5*time.Minute, false); err != nil {
		t.Fatal(err)
	}
	// Another device took over this item. The session reports that it is
	// closed, sends nothing more, and the screen prepares a new one.
	mu.Lock()
	closeNext = true
	mu.Unlock()
	if err := report(video.Progress, 6*time.Minute, false); !errors.Is(err, video.ErrSessionClosed) {
		t.Fatalf("progress on a closed session = %v", err)
	}
	if err := playback.Report(ctx, video.Report{Kind: video.Stop, Position: start + 7*time.Minute, Outcome: video.Stopped}); !errors.Is(err, video.ErrSessionClosed) {
		t.Fatalf("stop on a closed session = %v", err)
	}

	type row struct {
		session  string
		sequence int
		kind     string
		ms       int64
		paused   bool
		outcome  string
	}
	want := []row{
		{"ps_P2n8", 1, "start", 0, false, ""},
		{"ps_P2n8", 2, "progress", 70000, false, ""},
		{"ps_P2n8", 2, "progress", 70000, false, ""},
		{"ps_P2n8", 3, "pause", 75000, true, ""},
		{"ps_P2n8", 4, "progress", 75000, false, ""},
		{"ps_P2n8", 5, "seek", 300000, false, ""},
		{"ps_P2n8", 6, "progress", 360000, false, ""},
	}
	mu.Lock()
	defer mu.Unlock()
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(events), len(want), events)
	}
	ids := make(map[string]string)
	for i, event := range events {
		got := row{event.PlaySessionID, event.Sequence, event.Type, event.PositionMS, event.Paused, event.Outcome}
		if got != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got, want[i])
		}
		if previous, seen := ids[event.EventID]; seen && previous != event.raw {
			t.Errorf("event ID %s was reused with a different payload", event.EventID)
		}
		ids[event.EventID] = event.raw
	}
	if events[1].raw != events[2].raw {
		t.Errorf("the retry changed the payload: %s then %s", events[1].raw, events[2].raw)
	}
	if len(ids) != len(events)-1 {
		t.Errorf("expected one repeated event ID, got %d IDs for %d events", len(ids), len(events))
	}
}

func TestMPVGetsTheVerifiedRoot(t *testing.T) {
	service := newService(t)
	client := service.client(t)
	trust := client.RootFile()
	if trust == service.ca.rootFile || filepath.Dir(trust) != filepath.Dir(client.opts.SessionPath) {
		t.Fatalf("mpv root %s", trust)
	}
	info, err := os.Stat(trust)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("trust file %v, %v", info, err)
	}
	written, _ := os.ReadFile(trust)
	block, _ := pem.Decode(written)
	sum := sha256.Sum256(block.Bytes)
	if hex.EncodeToString(sum[:]) != service.ca.fingerprint {
		t.Fatal("the trust file holds other bytes than the verified root")
	}
	// A change to the configured file after start does not reach mpv.
	other := newCA(t)
	data, _ := os.ReadFile(other.rootFile)
	if err := os.WriteFile(service.ca.rootFile, data, 0600); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(trust); !bytes.Equal(again, written) {
		t.Fatal("the trust file follows the configured file")
	}
}

func TestStreamRequestStaysOnTheService(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/items/it_R7z3/playback-info", 200, "playback-episode-13")
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	playback, err := catalog.Prepare(context.Background(), "it_R7z3", video.Languages{})
	if err != nil {
		t.Fatal(err)
	}
	request := playback.Request(time.Minute)
	if !request.NoRedirects || request.From != 24*time.Minute || request.End != 48*time.Minute {
		t.Fatalf("request %+v", request)
	}
	if got := playback.Logical(30 * time.Minute); got != 6*time.Minute {
		t.Fatalf("logical offset %s", got)
	}
}

func TestStreamCheckFindsAClosedSession(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/items/it_R7z3/playback-info", 200, "playback-episode-13")
	var status int
	service.handle("HEAD /api/v1/streams/st_R3k7", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("HEAD without the device header")
		}
		w.WriteHeader(status)
	})
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	playback, _ := catalog.Prepare(context.Background(), "it_R7z3", video.Languages{})
	for _, tc := range []struct {
		status int
		closed bool
	}{{200, false}, {410, true}, {409, true}, {503, false}} {
		status = tc.status
		err := playback.Check(context.Background())
		if errors.Is(err, video.ErrSessionClosed) != tc.closed {
			t.Fatalf("HEAD %d gave %v", tc.status, err)
		}
	}
}

func TestETagCacheHasAByteBudget(t *testing.T) {
	client := newService(t).client(t)
	big := make([]byte, 3<<20)
	for i := range 4 {
		client.remember(fmt.Sprint(i), cached{etag: "e", body: big})
	}
	if client.cached > cacheBudget || len(client.cache) != 2 {
		t.Fatalf("cache holds %d bytes in %d entries", client.cached, len(client.cache))
	}
	if _, ok := client.cache["0"]; ok {
		t.Fatal("the oldest entry stayed")
	}
	client.remember("huge", cached{etag: "e", body: make([]byte, cacheBudget+1)})
	if _, ok := client.cache["huge"]; ok || client.cached > cacheBudget {
		t.Fatal("a body over the budget was cached")
	}
	client.remember("3", cached{etag: "f", body: []byte("small")})
	if client.cached != 3<<20+len("small") || len(client.order) != len(client.cache) {
		t.Fatalf("replacing an entry counted %d bytes, order %v", client.cached, client.order)
	}
}

func TestFrameRateAndHDR10Scanout(t *testing.T) {
	service := newService(t)
	service.json("POST /api/v1/items/it_P6w4/playback-info", 200, "playback-film-hdr")
	service.json("POST /api/v1/items/it_R7z3/playback-info", 200, "playback-episode-13")
	client := service.signedIn(t)
	catalog, _ := (&Provider{Client: client}).Catalog(context.Background())
	prepare := func(id string) mpv.Request {
		t.Helper()
		playback, err := catalog.Prepare(context.Background(), id, video.Languages{})
		if err != nil {
			t.Fatal(err)
		}
		return playback.Request(0)
	}
	// The HDR10 film: 23.976 fps, PQ, bt2020, 10 bit 4:2:0 HEVC.
	film := prepare("it_P6w4")
	if !film.HDR || !film.HDR10Scanout || film.FrameRate != 24000.0/1001 {
		t.Fatalf("HDR10 film HDR %v, scanout %v, rate %v", film.HDR, film.HDR10Scanout, film.FrameRate)
	}
	episode := prepare("it_R7z3")
	if episode.HDR || episode.HDR10Scanout || episode.FrameRate != 24000.0/1001 {
		t.Fatalf("SDR episode HDR %v, scanout %v, rate %v", episode.HDR, episode.HDR10Scanout, episode.FrameRate)
	}
	// A catalogue from before the new fields: null rate and colours. The
	// hdr_format rule still decides.
	data := fixture(t, "playback-film-hdr")
	var info map[string]any
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatal(err)
	}
	stream := info["media"].(map[string]any)["video"].(map[string]any)
	for _, key := range []string{"frame_rate", "color_range", "color_primaries", "color_transfer", "color_space", "pix_fmt"} {
		stream[key] = nil
	}
	old, _ := json.Marshal(info)
	service.handle("POST /api/v1/items/it_P6w4/playback-info", func(w http.ResponseWriter, r *http.Request) { send(w, 200, old) })
	if request := prepare("it_P6w4"); !request.HDR || !request.HDR10Scanout || request.FrameRate != 0 {
		t.Fatalf("null fields: HDR %v, scanout %v, rate %v", request.HDR, request.HDR10Scanout, request.FrameRate)
	}
}

func TestScanoutUsesTheStreamTransfer(t *testing.T) {
	text := func(value string) *string { return &value }
	ten, eight := 10, 8
	pq := func() *VideoStream {
		return &VideoStream{
			Codec: text("hevc"), BitDepth: &ten, HDRFormat: text("hdr10"),
			ColorRange: text("tv"), ColorPrimaries: text("bt2020"), ColorTransfer: text("smpte2084"),
			ColorSpace: text("bt2020nc"), PixFmt: text("yuv420p10le"),
		}
	}
	for _, tc := range []struct {
		name         string
		change       func(*VideoStream)
		hdr, pq, hlg bool
	}{
		{"hdr10", func(*VideoStream) {}, true, true, false},
		{"hdr10 without a hint", func(v *VideoStream) { v.HDRFormat = nil }, true, true, false},
		{"bit depth from pix_fmt", func(v *VideoStream) { v.BitDepth = nil }, true, true, false},
		{"hlg", func(v *VideoStream) { v.HDRFormat, v.ColorTransfer = text("hlg"), text("arib-std-b67") }, true, false, true},
		{"dolby vision", func(v *VideoStream) { v.HDRFormat = text("dolby_vision") }, true, false, false},
		{"full range", func(v *VideoStream) { v.ColorRange = text("pc") }, true, false, false},
		{"4:4:4", func(v *VideoStream) { v.PixFmt = text("yuv444p10le") }, true, false, false},
		{"8 bit", func(v *VideoStream) { v.BitDepth = &eight }, true, false, false},
		{"h264", func(v *VideoStream) { v.Codec = text("h264") }, true, false, false},
		{"bt709 transfer", func(v *VideoStream) { v.ColorTransfer = text("bt709") }, true, false, false},
	} {
		stream := pq()
		tc.change(stream)
		if hdr, pq, hlg := hdr(stream); hdr != tc.hdr || pq != tc.pq || hlg != tc.hlg {
			t.Errorf("%s: HDR %v, PQ scanout %v, HLG scanout %v", tc.name, hdr, pq, hlg)
		}
	}
}

func TestDutchPlaybackDefaults(t *testing.T) {
	order := 0
	dutch, english := "dut", "en-US"
	media := &Media{
		AudioTracks: []AudioTrack{
			{Language: &dutch, Default: true, EmbeddedOrder: &order},
		},
		SubtitleTracks: []SubtitleTrack{
			{Language: &english, Default: true, EmbeddedOrder: &order},
		},
	}
	stream := "/api/v1/streams/st_example"
	p := playback{client: newService(t).signedIn(t), info: PlaybackInfo{StreamURL: &stream, Media: media},
		languages: video.Languages{Audio: video.English, Subtitles: video.English, PreferOriginalDutch: true, StrictSubtitles: true}}
	request := p.Request(0)
	if !request.SubtitlesDisabled || request.Tracks == nil || request.Tracks.SubtitleOrder != nil || request.Tracks.AudioOrder == nil {
		t.Fatalf("Dutch audio without Dutch subtitles should start with captions off, got %+v", request.Tracks)
	}
	dutchRegional := "nl-BE"
	dutchOrder := 1
	media.SubtitleTracks = append(media.SubtitleTracks, SubtitleTrack{Language: &dutchRegional, EmbeddedOrder: &dutchOrder})
	request = p.Request(0)
	if request.Tracks == nil || request.Tracks.SubtitleOrder == nil || *request.Tracks.SubtitleOrder != 1 {
		t.Fatalf("expected Dutch subtitles, got %+v", request.Tracks)
	}
}
