package playback

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/NickBevers/iglo-home/internal/mpv"
)

func TestRelayOnlyReadsPreparedSource(t *testing.T) {
	var followed atomic.Bool
	redirect := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		followed.Store(true)
	}))
	defer redirect.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer private" || r.Header.Get("Range") != "bytes=0-2" {
			t.Error("did not preserve the prepared credential and byte range")
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, redirect.URL, http.StatusFound)
			return
		}
		w.Header().Set("Content-Range", "bytes 0-2/4")
		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, "abc")
	}))
	defer upstream.Close()

	player := New("http://127.0.0.1:8080")
	mux := http.NewServeMux()
	Mount(mux, player)
	check := func(target, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := mpv.Request{Source: upstream.URL + target, Headers: http.Header{"Authorization": {"Bearer private"}}}
		client, err := sourceClient(request)
		if err != nil {
			t.Fatal(err)
		}
		defer client.CloseIdleConnections()
		player.active = &session{id: "video-id", sourceKey: "source-key", ctx: context.Background(), request: request, client: client}
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Range", "bytes=0-2")
		got := httptest.NewRecorder()
		mux.ServeHTTP(got, req)
		if got.Code != status || got.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Fatalf("unexpected relay status or policy: %d %v", got.Code, got.Header())
		}
		return got
	}
	check("/direct", "/media/source/video-id", http.StatusNotFound)
	if got := check("/direct", "/media/source/source-key", http.StatusPartialContent); got.Body.String() != "abc" ||
		got.Header().Get("Content-Range") != "bytes 0-2/4" {
		t.Fatal("relay did not preserve the partial response")
	}
	check("/redirect", "/media/source/source-key", http.StatusBadGateway)
	if followed.Load() {
		t.Fatal("relay followed an upstream redirect")
	}
}
