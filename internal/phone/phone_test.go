package phone

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/input"
)

func TestPhonePage(t *testing.T) {
	handler := New(Config{AccessKey: "never-embed-this"})
	for path, want := range map[string]string{
		"/":                 `data-action="up"`,
		"/shell/phone.css":  "color-scheme",
		"/shell/phone.js":   "X-Iglo-Request",
		"/remote/remote.js": "ArrowRight",
	} {
		got := call(handler, http.MethodGet, path, "", "", "")
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), want) {
			t.Errorf("%s returned %d and did not contain %q", path, got.Code, want)
		}
		if strings.Contains(got.Body.String(), "never-embed-this") {
			t.Errorf("%s exposes access key", path)
		}
		if got.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s enables cross-origin access", path)
		}
	}
}

func TestMusicLink(t *testing.T) {
	for _, sample := range []struct {
		configured, remote, want string
	}{
		{"http://127.0.0.1:8791", "http://192.168.0.100:8090/", "http://192.168.0.100:8791"},
		{"http://[::1]:8791", "http://[fd00::10]:8090/", "http://[fd00::10]:8791"},
		{"https://music.example/player", "http://iglo.local:8090/", "https://music.example/player/"},
		{"http://secret@music.example/", "http://iglo.local:8090/", ""},
		{"", "http://iglo.local:8090/", ""},
	} {
		handler := New(Config{MusicURL: sample.configured})
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, sample.remote, nil))
		html := res.Body.String()
		if sample.want == "" {
			if strings.Contains(html, "Open Iglo Music") {
				t.Errorf("unexpected music link for %q", sample.configured)
			}
		} else if !strings.Contains(html, `href="`+sample.want+`"`) || !strings.Contains(html, "Open Iglo Music") {
			t.Errorf("music link for %q should open %s", sample.configured, sample.want)
		}
		if strings.Contains(html, "data-view=") {
			t.Error("phone remote still has music tabs")
		}
	}
}

func TestRemoteActions(t *testing.T) {
	actions := make(chan input.Action, 2)
	handler := New(Config{Actions: actions})
	for _, sample := range []struct {
		method, header, mediaType, body string
		want                            int
	}{
		{http.MethodGet, "1", "", "", http.StatusMethodNotAllowed},
		{http.MethodOptions, "", "", "", http.StatusMethodNotAllowed},
		{http.MethodPost, "", "application/json", `{"kind":"up"}`, http.StatusForbidden},
		{http.MethodPost, "0", "application/json", `{"kind":"up"}`, http.StatusForbidden},
		{http.MethodPost, "1", "text/plain", `{"kind":"up"}`, http.StatusUnsupportedMediaType},
		{http.MethodPost, "1", "application/json", `{"kind":"up","extra":1}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"up"}{}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"up","text":"x"}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"invalid"}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"text","text":"\n"}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"text","text":"` + strings.Repeat("x", 201) + `"}`, http.StatusBadRequest},
		{http.MethodPost, "1", "application/json", `{"kind":"text","text":"` + strings.Repeat("x", maxRequestBytes) + `"}`, http.StatusRequestEntityTooLarge},
		{http.MethodPost, "1", "application/json", `{"kind":"up"}`, http.StatusNoContent},
		{http.MethodPost, "1", "application/json; charset=utf-8", `{"kind":"text","text":"Déjà vu"}`, http.StatusNoContent},
	} {
		got := callWithType(handler, sample.method, "/api/action", sample.header, "", sample.mediaType, sample.body)
		if got.Code != sample.want {
			t.Errorf("%s %q %q: status = %d, want %d", sample.method, sample.header, sample.body[:min(len(sample.body), 65)], got.Code, sample.want)
		}
	}
	if len(actions) != 2 {
		t.Fatalf("got %d actions, want two", len(actions))
	}
	if action := <-actions; action.At.IsZero() || action != (input.Action{Kind: input.Up, At: action.At}) {
		t.Errorf("got %+v, want Up", action)
	}
	if action := <-actions; action.At.IsZero() || action != (input.Action{Kind: input.Text, Text: "Déjà vu", At: action.At}) {
		t.Errorf("got %+v, want search text", action)
	}
}

func TestPhoneAccessKey(t *testing.T) {
	handler := New(Config{AccessKey: "remote-only"})
	for _, path := range []string{"/api/info", "/api/music", "/api/action", "/api/music/action"} {
		method := http.MethodGet
		if strings.HasSuffix(path, "action") {
			method = http.MethodPost
		}
		if got := call(handler, method, path, "1", "Bearer wrong", `{"kind":"up"}`); got.Code != http.StatusUnauthorized {
			t.Errorf("%s returned %d with bad key", path, got.Code)
		}
	}
	got := call(handler, http.MethodGet, "/api/info", "", "bearer remote-only", "")
	if got.Code != http.StatusOK {
		t.Errorf("correct key returned %d", got.Code)
	}
	got = call(handler, http.MethodPost, "/api/music/action", "", "Bearer remote-only", `{"kind":"stop"}`)
	if got.Code != http.StatusForbidden {
		t.Errorf("access key bypasses mutation header: status %d", got.Code)
	}
}

func TestMusicCallbacks(t *testing.T) {
	var commands []input.Kind
	handler := New(Config{
		MusicState: func(context.Context) (MusicState, error) {
			track := Track{Title: "Current track", Artist: "Artist", Duration: math.Inf(1)}
			return MusicState{State: "playing", Track: &track, Position: math.NaN(), Queue: []Track{track}}, nil
		},
		MusicAction: func(_ context.Context, kind input.Kind) error {
			commands = append(commands, kind)
			return nil
		},
	})
	got := call(handler, http.MethodGet, "/api/music", "", "", "")
	var state MusicState
	if err := json.Unmarshal(got.Body.Bytes(), &state); got.Code != http.StatusOK || err != nil {
		t.Fatalf("decode state: status %d, %v", got.Code, err)
	}
	if state.Track == nil || state.Track.Title != "Current track" || state.Track.Duration != 0 || state.Position != 0 || len(state.Queue) != 1 {
		t.Errorf("unexpected music state: %+v", state)
	}
	for _, req := range []struct {
		body string
		want int
	}{
		{`{"kind":"next"}`, http.StatusNoContent},
		{`{"kind":"stop"}`, http.StatusNoContent},
		{`{"kind":"ok"}`, http.StatusBadRequest},
		{`{"kind":"next","text":"x"}`, http.StatusBadRequest},
	} {
		if got := call(handler, http.MethodPost, "/api/music/action", "1", "", req.body); got.Code != req.want {
			t.Errorf("%s gave %d, want %d", req.body, got.Code, req.want)
		}
	}
	if len(commands) != 2 || commands[0] != input.Next || commands[1] != input.Stop {
		t.Errorf("commands = %v, want next and stop", commands)
	}
}

func TestMusicErrorsHideServiceDetails(t *testing.T) {
	handler := New(Config{
		MusicState: func(context.Context) (MusicState, error) {
			return MusicState{}, errors.New("private service details")
		},
	})
	got := call(handler, http.MethodGet, "/api/music", "", "", "")
	if got.Code != http.StatusServiceUnavailable || strings.Contains(got.Body.String(), "private") {
		t.Errorf("music error returned %d and %q", got.Code, got.Body.String())
	}
}

func call(handler http.Handler, method, path, header, authorization, body string) *httptest.ResponseRecorder {
	return callWithType(handler, method, path, header, authorization, "application/json", body)
}

func callWithType(handler http.Handler, method, path, header, authorization, mediaType, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("X-Iglo-Request", header)
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Content-Type", mediaType)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}
