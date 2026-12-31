package games

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func reply(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) }
}

func refuse(status int, code string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"error":%q}`, code)
	}
}

const pebble = `{"id":"file1","system_id":"gba","title":"Sky Pebble","full_title":"Sky Pebble (USA)","has_cover":true,"versions":2,"version":"USA","category":"other"}`

func TestVersionRoutes(t *testing.T) {
	var sent []string
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		route := r.Method + " " + strings.TrimPrefix(r.URL.RequestURI(), "/api/gaming/tv/v1")
		sent = append(sent, route+string(body))
		switch {
		case strings.HasSuffix(route, "/categories"):
			io.WriteString(w, `{"categories":[{"id":"all","label":"All games","count":9},{"id":"japan","label":"Japan only","count":7}]}`)
		case strings.HasPrefix(route, "GET /games?"):
			io.WriteString(w, `{"grouped":true,"games":[`+pebble+`],"next_cursor":"n"}`)
		case strings.HasSuffix(route, "/versions"):
			io.WriteString(w, `{"versions":[{"id":"file1","system_id":"gba","title":"Sky Pebble","has_cover":false,"version":"USA","default":true},
				{"id":"file2","system_id":"gba","title":"Sky Pebble","has_cover":false,"version":"Europe","default":false,"chosen":true,"save_at":"2026-12-30T14:05:00Z","checkpoint_at":"2026-12-30T15:05:00Z"}],
				"saves":"known","start":"file2"}`)
		case strings.HasPrefix(route, "GET /random"):
			io.WriteString(w, `{"game":`+pebble+`}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}).(VersionCatalog)
	ctx, at := t.Context(), time.Date(2026, 12, 30, 14, 5, 0, 0, time.UTC)
	game := Game{ID: "file1", SystemID: "gba", Title: "Sky Pebble", FullTitle: "Sky Pebble (USA)", HasCover: true, Versions: 2, Version: "USA"}
	if list, err := c.Categories(ctx, "gba"); err != nil || !slices.Equal(list, []Category{{"all", "All games", 9}, {"japan", "Japan only", 7}}) {
		t.Error(list, err)
	}
	if page, err := c.Grouped(ctx, "gba", "all", "peb & le", "a+b"); err != nil || len(page.Games) != 1 || page.Games[0] != game || page.NextCursor != "n" {
		t.Error(page, err)
	}
	if _, err := c.Grouped(ctx, "", "", "", ""); err != nil {
		t.Error(err)
	}
	list, err := c.Versions(ctx, "a/b")
	if err != nil || !list.Known || list.Start != "file2" || len(list.List) != 2 || !list.List[0].Default || !list.List[0].Save.IsZero() {
		t.Error(list, err)
	} else if europe := list.List[1]; europe.Version != "Europe" || !europe.Chosen || !europe.Save.Equal(at) || !europe.EventSave.IsZero() || !europe.Checkpoint.Equal(at.Add(time.Hour)) {
		t.Error(europe)
	}
	if got, err := c.Random(ctx, "gba", "all"); err != nil || got != game {
		t.Error(got, err)
	}
	if _, err := c.Random(ctx, "", ""); err != nil {
		t.Error(err)
	}
	if err := errors.Join(c.ChooseVersion(ctx, "a/b"), c.ForgetVersion(ctx, "a/b")); err != nil {
		t.Error(err)
	}
	want := []string{"GET /systems/gba/categories", "GET /games?category=all&cursor=a%2Bb&grouped=1&q=peb+%26+le&system=gba", "GET /games?grouped=1",
		"GET /games/a%2Fb/versions", "GET /random?category=all&system=gba", "GET /random", "PUT /games/a%2Fb/version", "DELETE /games/a%2Fb/version"}
	if !slices.Equal(sent, want) {
		t.Errorf("sent %q", sent)
	}
}

// An older service has no routes for this and ignores what it does not know.
func TestVersionsOfAnOldService(t *testing.T) {
	old := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/games") {
			io.WriteString(w, `{"games":[{"id":"file1","system_id":"gba","title":"Sky Pebble"}],"next_cursor":""}`)
			return
		}
		http.NotFound(w, r)
	}).(VersionCatalog)
	ctx := t.Context()
	_, categories := old.Categories(ctx, "gba")
	_, grouped := old.Grouped(ctx, "gba", "all", "", "")
	_, versions := old.Versions(ctx, "file1")
	_, random := old.Random(ctx, "gba", "all")
	for name, err := range map[string]error{"categories": categories, "grouped": grouped, "versions": versions, "random": random,
		"choose": old.ChooseVersion(ctx, "file1"), "forget": old.ForgetVersion(ctx, "file1")} {
		if !errors.Is(err, ErrNoRoute) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestVersionErrors(t *testing.T) {
	ctx := t.Context()
	if _, err := testCatalog(t, refuse(400, "invalid_cursor")).(VersionCatalog).Grouped(ctx, "gba", "all", "", "old"); !errors.Is(err, ErrCursor) {
		t.Error("cursor:", err)
	}
	// This is a new service whose library changed, so today's list is no answer.
	if _, err := testCatalog(t, refuse(404, "system_missing")).(VersionCatalog).Categories(ctx, "gba"); err == nil || errors.Is(err, ErrNoRoute) {
		t.Error("console:", err)
	}
	if _, err := testCatalog(t, refuse(404, "game_missing")).(VersionCatalog).Random(ctx, "gba", "all"); !errors.Is(err, ErrGameMissing) {
		t.Error("random:", err)
	}
	if err := testCatalog(t, refuse(503, "host_offline")).(VersionCatalog).ChooseVersion(ctx, "file1"); !errors.Is(err, ErrHostOffline) {
		t.Error("choose:", err)
	}
	if err := testCatalog(t, reply("")).(VersionCatalog).ChooseVersion(ctx, "file1"); err == nil {
		t.Error("a plain 200 counts as chosen")
	}
}

func TestVersionRepliesAreChecked(t *testing.T) {
	ctx := t.Context()
	version := func(id string) string {
		return `{"id":"` + id + `","system_id":"gba","title":"Sky Pebble","version":"USA"}`
	}
	many := func(count int) string {
		all := make([]string, count)
		for i := range all {
			all[i] = version(fmt.Sprint("file", i))
		}
		return strings.Join(all, ",")
	}
	versions := func(list, saves, start string) string {
		return `{"versions":[` + list + `],"saves":"` + saves + `","start":"` + start + `"}`
	}
	for name, test := range map[string]struct {
		body string
		good bool
	}{
		"100 versions":     {versions(many(100), "unknown", "file99"), true},
		"101 versions":     {versions(many(101), "known", "file0"), false},
		"none":             {versions("", "known", "file0"), false},
		"foreign start":    {versions(many(2), "known", "other"), false},
		"no start":         {versions(many(2), "known", ""), false},
		"other word":       {versions(many(2), "maybe", "file0"), false},
		"twice":            {versions(version("file0")+","+version("file0"), "known", "file0"), false},
		"other console":    {versions(version("file0")+","+strings.Replace(version("file1"), "gba", "gbc", 1), "known", "file0"), false},
		"no label":         {versions(strings.Replace(version("file0"), "USA", "", 1), "known", "file0"), false},
		"control in label": {versions(strings.Replace(version("file0"), "USA", `U\nA`, 1), "known", "file0"), false},
	} {
		list, err := testCatalog(t, reply(test.body)).(VersionCatalog).Versions(ctx, "file0")
		if (err == nil) != test.good {
			t.Errorf("%s: %v", name, err)
		}
		if test.good && list.Known {
			t.Errorf("%s: unknown saves pass for known", name)
		}
	}
	for name, body := range map[string]string{
		"no versions": strings.Replace(pebble, `"versions":2`, `"versions":0`, 1), "no label": strings.Replace(pebble, `"version":"USA"`, `"version":""`, 1),
		"event save": strings.Replace(pebble, `{`, `{"save":"event",`, 1), "no id": strings.Replace(pebble, `file1`, ``, 1),
	} {
		if !json.Valid([]byte(body)) {
			t.Fatal(body)
		}
		if _, err := testCatalog(t, reply(`{"grouped":true,"games":[`+body+`],"next_cursor":""}`)).(VersionCatalog).Grouped(ctx, "gba", "all", "", ""); err == nil {
			t.Error("list:", name)
		}
		if _, err := testCatalog(t, reply(`{"game":`+body+`}`)).(VersionCatalog).Random(ctx, "gba", "all"); err == nil {
			t.Error("random:", name)
		}
	}
	for name, body := range map[string]string{"none": ``, "twice": `{"id":"all","label":"All","count":1},{"id":"all","label":"All","count":1}`,
		"count": `{"id":"all","label":"All","count":-1}`, "label": `{"id":"all","label":"","count":1}`} {
		if _, err := testCatalog(t, reply(`{"categories":[`+body+`]}`)).(VersionCatalog).Categories(ctx, "gba"); err == nil {
			t.Error("categories:", name)
		}
	}
}
