package games

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testCA(t *testing.T, server *httptest.Server) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(path, cert, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testCatalog(t *testing.T, serve http.HandlerFunc) Catalog {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-secret" {
			t.Error("wrong bearer")
		}
		if !strings.HasPrefix(r.URL.Path, "/api/gaming/tv/v1/") {
			t.Errorf("wrong base path %q", r.URL.Path)
		}
		serve(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := NewCatalog(server.URL+"/", "test-secret", testCA(t, server))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestRecentGames(t *testing.T) {
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/api/gaming/tv/v1/recent" {
			t.Errorf("history request: %s %s", r.Method, r.URL)
		}
		io.WriteString(w, `{"games":[{"id":"second","system_id":"gba","title":"Second","has_cover":true},{"id":"first","system_id":"gba","title":"First"}]}`)
	})
	items, err := c.(RecentCatalog).Recent(t.Context())
	if err != nil || len(items) != 2 || items[0].ID != "second" || !items[0].HasCover || items[1].ID != "first" {
		t.Fatalf("history: %v, %v", items, err)
	}
	old := testCatalog(t, http.NotFound)
	if _, err := old.(RecentCatalog).Recent(t.Context()); !errors.Is(err, ErrRecentUnavailable) {
		t.Fatalf("old service: %v", err)
	}
}

func TestReleaseRetriesOnceOnServiceUnavailable(t *testing.T) {
	var calls atomic.Int32
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/api/gaming/tv/v1/launches/this-session" {
			t.Errorf("release request: %s %s", r.Method, r.URL)
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.Cancel(t.Context(), "this-session"); err != nil || calls.Load() != 2 {
		t.Fatalf("release requests: %d, %v", calls.Load(), err)
	}
}

func TestCatalogRequests(t *testing.T) {
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + strings.TrimPrefix(r.URL.EscapedPath(), "/api/gaming/tv/v1") {
		case "GET /systems":
			io.WriteString(w, `{"systems":[{"id":"gba","label":"Game Boy Advance","count":1}]}`)
		case "GET /games":
			if r.URL.RawQuery != "" {
				q := r.URL.Query()
				if q.Get("q") != "Pokémon + &" || q.Get("system") != "gba" || q.Get("cursor") != "a?b+c=" {
					t.Errorf("wrong query %v", q)
				}
			}
			io.WriteString(w, `{"games":[{"id":"a/b","system_id":"gba","title":"Emerald","full_title":"Emerald (USA)","has_cover":true}],"next_cursor":"next"}`)
		case "GET /games/a%2Fb/cover":
			io.WriteString(w, "art")
		case "POST /launches":
			var body map[string]string
			if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 2 || body["game_id"] != "a/b" || body["request_id"] != "request" {
				t.Error("wrong launch body")
			}
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"a?b","app":"Iglo game session"}`)
		case "DELETE /launches/a%3Fb":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	})
	ctx := t.Context()
	systems, err := c.Systems(ctx)
	if err != nil || len(systems) != 1 || systems[0] != (System{"gba", "Game Boy Advance", 1}) {
		t.Fatalf("systems %v, %v", systems, err)
	}
	if _, err := c.Games(ctx, "", "", ""); err != nil {
		t.Fatal(err)
	}
	page, err := c.Games(ctx, "gba", "Pokémon + &", "a?b+c=")
	if err != nil || len(page.Games) != 1 || page.Games[0] != (Game{ID: "a/b", SystemID: "gba", Title: "Emerald", FullTitle: "Emerald (USA)", HasCover: true}) || page.NextCursor != "next" {
		t.Fatalf("page %v, %v", page, err)
	}
	cover, err := c.Cover(ctx, page.Games[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(cover)
	cover.Close()
	if err != nil || string(data) != "art" {
		t.Fatalf("cover %q, %v", data, err)
	}
	launch, err := c.Prepare(ctx, page.Games[0].ID, "request", LaunchOptions{})
	if err != nil || launch != (Launch{"a?b", "Iglo game session"}) {
		t.Fatalf("launch %v, %v", launch, err)
	}
	if err := c.Cancel(ctx, launch.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogFailure(t *testing.T) {
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cover") {
			http.NotFound(w, r)
			return
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusConflict)
		fmt.Fprintf(w, `{"error":%q,"detail":"test-secret"}`, body["game_id"])
	})
	if _, err := c.Cover(t.Context(), "missing"); !errors.Is(err, ErrCoverMissing) {
		t.Fatal(err)
	}
	for code, want := range map[string]error{"host_offline": ErrHostOffline, "session_busy": ErrSessionBusy, "unsupported_console": ErrUnsupportedConsole, "core_missing": ErrCoreMissing, "game_missing": ErrGameMissing} {
		if _, err := c.Prepare(t.Context(), code, "request", LaunchOptions{}); !errors.Is(err, want) {
			t.Errorf("%s returned %v", code, err)
		}
	}
	if _, err := c.Prepare(t.Context(), "test-secret", "request", LaunchOptions{}); err == nil || strings.Contains(err.Error(), "test-secret") {
		t.Error("unsafe error")
	}
}

func TestCatalogCancelSearch(t *testing.T) {
	started := make(chan struct{})
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.Games(ctx, "", "emerald", ""); done <- err }()
	select {
	case <-started:
		cancel()
	case <-ctx.Done():
		t.Fatal("request did not start")
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCatalogRejectsRedirects(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect") }))
	defer target.Close()
	client := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	})
	if _, err := client.Systems(t.Context()); err == nil {
		t.Error("redirect succeeded")
	}
}

func TestCatalogLimits(t *testing.T) {
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cover") {
			w.Header().Set("Content-Length", "10485761")
			return
		}
		io.WriteString(w, `{"systems":[]}`+strings.Repeat(" ", 1<<20))
	})
	if _, err := c.Systems(t.Context()); !errors.Is(err, errCatalogResponse) {
		t.Fatal(err)
	}
	if _, err := c.Cover(t.Context(), "large"); !errors.Is(err, errCatalogResponse) {
		t.Fatal(err)
	}
}

func TestCatalogSettings(t *testing.T) {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	ca := testCA(t, server)
	for _, origin := range []string{"", "http://host", "https://user:test-secret@host", "https://host/path", "https://host?key=test-secret", "https://host#fragment"} {
		if _, err := NewCatalog(origin, "test-secret", ca); err == nil || strings.Contains(err.Error(), "test-secret") {
			t.Error("invalid origin or unsafe error")
		}
	}
	if _, err := NewCatalog(server.URL, "", ca); err == nil {
		t.Error("accepted empty bearer")
	}
	if _, err := NewCatalog(server.URL, "test-secret", ""); err == nil {
		t.Error("accepted missing CA")
	}
}

func TestCatalogRejectedToken(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "test-secret", status)
		})
		if _, err := c.Games(t.Context(), "", "game", ""); err != ErrTVToken {
			t.Errorf("status %d returned %v", status, err)
		}
	}
}

func TestPrepareWithGameAutosave(t *testing.T) {
	client := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["auto_save"] != true {
			t.Errorf("launch did not opt in to autosave: %v, %v", body, err)
		}
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{"id":"ready","app":"Iglo game session"}`)
	})
	if _, err := client.Prepare(t.Context(), "test-game", "request", LaunchOptions{AutoSave: true}); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogRemoveRecent(t *testing.T) {
	status, reply := http.StatusNoContent, ""
	var requests []string
	client := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		w.WriteHeader(status)
		io.WriteString(w, reply)
	})
	remover := client.(RecentRemover)
	for _, save := range []Save{MainSave, EventSave} {
		if err := remover.RemoveRecent(t.Context(), "test-game", save); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"DELETE /api/gaming/tv/v1/recent/test-game", "DELETE /api/gaming/tv/v1/recent/test-game?save=event"}
	if !slices.Equal(requests, want) {
		t.Fatalf("requests %q, want %q", requests, want)
	}
	for name, test := range map[string]struct {
		status int
		reply  string
		want   error
	}{
		"old supervisor": {404, `{"error":"unavailable"}`, ErrRemoveUnsupported},
		"old service":    {404, "404 page not found", ErrRemoveUnsupported},
		"old verb":       {405, "Method Not Allowed", ErrRemoveUnsupported},
		"missing":        {404, `{"error":"game_missing"}`, ErrGameMissing},
		"offline":        {503, `{"error":"host_offline"}`, errCatalogOffline},
		"not 204":        {200, "{}", errCatalogResponse},
	} {
		status, reply = test.status, test.reply
		if err := remover.RemoveRecent(t.Context(), "test-game", MainSave); !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
	sent := len(requests)
	if remover.RemoveRecent(t.Context(), "..", MainSave) == nil || remover.RemoveRecent(t.Context(), "game", "other") == nil || len(requests) != sent {
		t.Error("sent a request it should refuse")
	}
}

func TestCatalogRecentSaves(t *testing.T) {
	client := testCatalog(t, func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"games":[{"id":"a","system_id":"gba","title":"A","save":"event"},{"id":"a","system_id":"gba","title":"A"},{"id":"b","system_id":"gba","title":"B","save":"other"}]}`)
	})
	found, err := client.(RecentCatalog).Recent(t.Context())
	if err != nil || len(found) != 2 || found[0].Save != EventSave || found[1].Save != MainSave {
		t.Fatalf("recent: %+v, %v", found, err)
	}
}
