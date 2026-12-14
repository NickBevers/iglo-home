package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/draw"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/music"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/brandicon"
	"github.com/NickBevers/iglo-home/internal/ui/homebutton"
	"github.com/NickBevers/iglo-home/internal/ui/musicpairing"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
	"github.com/NickBevers/iglo-music/api"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestMusicPairingScreen(t *testing.T) {
	const token = "fixture-player-credential"
	const origin = "https://192.0.2.1:8793"
	fingerprint := strings.TrimSpace(strings.Repeat("ABCD ", 16))
	code := api.PairCode{Code: "0123456789ABCDEF", Fingerprint: fingerprint, Origins: []string{origin}}
	// Use a noncanonical key order to catch URI reconstruction by the TV.
	code.URI = "iglomusic://pair?v=1&origin=https%3A%2F%2F192.0.2.1%3A8793&code=" + code.Code + "&fp=" + strings.Repeat("ABCD", 16)
	var requests atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(api.PlayerState{State: api.Stopped})
	})
	mux.HandleFunc("POST /api/pair/code", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-Iglo-Request") != "1" {
			t.Error("pair request lacks its authorization or request header")
		}
		if requests.Add(1) > 1 {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"HTTPS is off"}`))
			return
		}
		response := code
		response.ExpiresAt = time.Now().Add(2 * time.Second)
		_ = json.NewEncoder(w).Encode(response)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client, err := music.New(server.URL, token)
	if err != nil {
		t.Fatal(err)
	}
	s := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 20)}
	actions := make(chan input.Action, 2)
	m := musicScreen{client}
	done := make(chan error, 1)
	go func() {
		frame := image.NewRGBA(display.Bounds())
		pane := settingsPane{
			pages: settingsPages(sections, Options{Music: client}),
			look:  &appearance{}, now: time.Now,
			pairPhone: func(ctx context.Context) (bool, error) {
				return m.runPairing(ctx, s, frame, actions, time.Now)
			},
		}
		_, err := pane.run(t.Context(), s, frame, actions, settings.Music)
		done <- err
	}()
	actions <- input.Action{Kind: input.Right}
	actions <- input.Action{Kind: input.OK}
	qrArea := image.Rect((theme.Width-theme.MusicPairQRSize)/2, theme.MusicPairQRTop,
		(theme.Width+theme.MusicPairQRSize)/2, theme.MusicPairQRTop+theme.MusicPairQRSize)
	pixel := image.Pt(theme.Width/2, theme.MusicPairQRTop+theme.MusicPairQRSize/2)
	waitFor(t, "pairing code", func() bool {
		ink := s.Snapshot(image.Rectangle{Min: pixel, Max: pixel.Add(image.Pt(1, 1))}).RGBAAt(pixel.X, pixel.Y)
		return ink == theme.MusicPairQRLight || ink == theme.MusicPairQRDark
	})
	// Shift the crop into zero-based coordinates for the decoder.
	pixels := s.Snapshot(qrArea)
	imageForPhone := image.NewRGBA(image.Rectangle{Max: qrArea.Size()})
	draw.Draw(imageForPhone, imageForPhone.Bounds(), pixels, qrArea.Min, draw.Src)
	bitmap, err := gozxing.NewBinaryBitmapFromImage(imageForPhone)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := qrcode.NewQRCodeReader().DecodeWithoutHints(bitmap)
	if err != nil || decoded.GetText() != code.URI {
		t.Fatalf("the TV image did not decode to the exact pairing URI: %v", err)
	}
	waitFor(t, "expired pairing code to disappear", func() bool {
		return s.Snapshot(image.Rectangle{Min: pixel, Max: pixel.Add(image.Pt(1, 1))}).RGBAAt(pixel.X, pixel.Y) == theme.MusicBackground
	})
	if requests.Load() != 1 {
		t.Fatal("the pairing screen fetched a replacement on its own")
	}
	actions <- input.Action{Kind: input.OK}
	waitFor(t, "new code request", func() bool { return requests.Load() == 2 })
	page := m.pairCode(t.Context())
	if page.message != "HTTPS is off. Check LISTEN_TLS on the music player." {
		t.Fatal("missing pairing conflict or setup hint")
	}
	actions <- input.Action{Kind: input.Back}
	actions <- input.Action{Kind: input.Back}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPairingStatusPoll(t *testing.T) {
	const id = "AAAAAAAAAAAAAAAAAAAAAA"
	const token = "fixture-player-credential"
	for _, tc := range []struct {
		name      string
		responses []api.PairState
		want      api.PairState
	}{
		{"waiting then paired", []api.PairState{api.PairWaiting, api.PairPaired}, api.PairPaired},
		{"expired", []api.PairState{api.PairExpired}, api.PairExpired},
		{"replaced", []api.PairState{api.PairReplaced}, api.PairReplaced},
		{"unknown ID", []api.PairState{"unknown"}, api.PairExpired},
		{"interrupted request then paired", []api.PairState{"disconnect", api.PairPaired}, api.PairPaired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/pair/status/"+id ||
					r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("X-Iglo-Request") != "" {
					t.Error("unexpected pairing status request")
				}
				index := int(calls.Add(1)) - 1
				if index >= len(tc.responses) {
					t.Error("polling continued after a terminal result")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch response := tc.responses[index]; response {
				case "unknown":
					w.WriteHeader(http.StatusNotFound)
				case "disconnect":
					conn, _, err := http.NewResponseController(w).Hijack()
					if err != nil {
						t.Error("could not simulate network interruption")
						return
					}
					_ = conn.Close()
				default:
					_ = json.NewEncoder(w).Encode(api.PairStatus{State: response})
				}
			}))
			defer server.Close()
			client, err := music.New(server.URL, token)
			if err != nil {
				t.Fatal(err)
			}
			ticks := make(chan time.Time, len(tc.responses)+1)
			for i := 0; i <= len(tc.responses); i++ {
				ticks <- time.Unix(int64(i)*2, 0)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if got := (musicScreen{client}).pollPairStatus(ctx, id, ticks); got != tc.want {
				t.Fatalf("pairing state = %s, want %s", got, tc.want)
			}
			if calls.Load() != int32(len(tc.responses)) {
				t.Fatalf("unexpected request count %d", calls.Load())
			}
		})
	}
}

func TestPairingCompletionOnScreen(t *testing.T) {
	const id = "AAAAAAAAAAAAAAAAAAAAAA"
	const origin = "https://192.0.2.1:8793"
	for _, confirm := range []bool{false, true} {
		t.Run(map[bool]string{true: "paired", false: "back cancels lookup"}[confirm], func(t *testing.T) {
			statusStarted := make(chan struct{})
			statusCanceled := make(chan struct{})
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/pair/code", func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(api.PairCode{
					Code: "0123456789ABCDEF", Status: id, ExpiresAt: time.Now().Add(5 * time.Minute),
					Fingerprint: strings.TrimSpace(strings.Repeat("ABCD ", 16)), Origins: []string{origin},
					URI: "iglomusic://pair?origin=https%3A%2F%2F192.0.2.1%3A8793&code=0123456789ABCDEF&v=1&fp=" + strings.Repeat("ABCD", 16),
				})
			})
			mux.HandleFunc("GET /api/pair/status/"+id, func(w http.ResponseWriter, r *http.Request) {
				close(statusStarted)
				if confirm {
					redeemed := time.Now()
					_ = json.NewEncoder(w).Encode(api.PairStatus{State: api.PairPaired, PairedAt: &redeemed})
					return
				}
				<-r.Context().Done()
				close(statusCanceled)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			client, err := music.New(server.URL, "")
			if err != nil {
				t.Fatal(err)
			}
			screen := &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 10)}
			actions := make(chan input.Action, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := (musicScreen{client}).runPairing(ctx, screen, image.NewRGBA(display.Bounds()), actions, time.Now)
				done <- err
			}()
			screen.waitForPage(t)
			select {
			case <-statusStarted:
			case <-ctx.Done():
				t.Fatal("the pairing status request did not start")
			}
			if confirm {
				renderer, err := musicpairing.New()
				if err != nil {
					t.Fatal(err)
				}
				want := image.NewRGBA(display.Bounds())
				renderer.Draw(want, musicpairing.State{Paired: true}, "", false, 0, true)
				icons, err := brandicon.Load()
				if err != nil {
					t.Fatal(err)
				}
				homebutton.Draw(want, icons, homebutton.Bounds(), false)
				waitFor(t, "paired screen", func() bool {
					return bytes.Equal(want.Pix, screen.Snapshot(display.Bounds()).Pix)
				})
				actions <- input.Action{Kind: input.OK}
			} else {
				actions <- input.Action{Kind: input.Back}
				select {
				case <-statusCanceled:
				case <-ctx.Done():
					t.Fatal("Back did not cancel the pairing status request")
				}
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
