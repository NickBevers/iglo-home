package games

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

var testDigest = strings.Repeat("a", 64)

func TestCatalogEventRoutes(t *testing.T) {
	var sent []string
	c := testCatalog(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		route := r.Method + " " + strings.TrimPrefix(r.URL.EscapedPath(), "/api/gaming/tv/v1/games/a%2Fb")
		query := ""
		if r.URL.RawQuery != "" {
			query = "?" + r.URL.RawQuery
		}
		sent = append(sent, route+query+" "+string(body))
		switch route {
		case "GET /checkpoints":
			io.WriteString(w, `{"checkpoints":[{"id":"c-1","kind":"manual","name":"","created_at":"2026-12-30T14:05:00Z","compatible":true}]}`)
		case "GET /events":
			io.WriteString(w, `{"events":[{"id":"e-1","title":"Ticket","detail":"Gift"}],"event_save":true}`)
		case "POST /events/e-1/preview":
			io.WriteString(w, `{"digest":"`+testDigest+`","title":"Ticket","changes":["Adds a ticket."],"collect":"Ask at the harbor."}`)
		case "POST /events/e-1/apply":
			io.WriteString(w, `{"collect":"Ask at the harbor.","backup_id":"b-1"}`)
		case "GET /save-backups":
			io.WriteString(w, `{"backups":[{"id":"b-1","created_at":"2026-12-30T14:05:00Z","reason":"event"}]}`)
		case "POST /save-backups/b-1/restore":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusCreated)
			io.WriteString(w, `{"id":"l","app":"Iglo game session"}`)
		}
	})
	ctx := t.Context()
	at := time.Date(2026, 12, 30, 14, 5, 0, 0, time.UTC)
	points, err := c.Checkpoints(ctx, "a/b", MainSave)
	if err != nil || len(points) != 1 || points[0] != (Checkpoint{"c-1", "manual", "", at, true}) {
		t.Fatal(points, err)
	}
	if list, err := c.Events(ctx, "a/b"); err != nil || !list.EventSave || len(list.Events) != 1 || list.Events[0] != (Event{ID: "e-1", Title: "Ticket", Detail: "Gift"}) {
		t.Fatal(list, err)
	}
	if preview, err := c.PreviewEvent(ctx, "a/b", "e-1"); err != nil || preview.Digest != testDigest || len(preview.Changes) != 1 {
		t.Fatal(preview, err)
	}
	if collect, err := c.ApplyEvent(ctx, "a/b", "e-1", testDigest); err != nil || collect != "Ask at the harbor." {
		t.Fatal(collect, err)
	}
	if backups, err := c.SaveBackups(ctx, "a/b"); err != nil || len(backups) != 1 || backups[0] != (SaveBackup{"b-1", at, "event"}) {
		t.Fatal(backups, err)
	}
	if err := c.RestoreBackup(ctx, "a/b", "b-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Prepare(ctx, "g", "r", LaunchOptions{AutoSave: true, CheckpointID: "c-1"}); err != nil {
		t.Fatal(err)
	}
	if want := `{"digest":"` + testDigest + `"}`; !strings.HasSuffix(sent[3], want) {
		t.Error("wrong apply body", sent[3])
	}
	if want := `{"auto_save":true,"checkpoint_id":"c-1","game_id":"g","request_id":"r"}`; !strings.HasSuffix(sent[6], want) {
		t.Error("wrong launch body", sent[6])
	}

	if _, err := c.Checkpoints(ctx, "a/b", EventSave); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Prepare(ctx, "g", "r", LaunchOptions{AutoSave: true, CheckpointID: "c-1", Save: EventSave}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sent[7], "GET /checkpoints?save=event") {
		t.Error("wrong event checkpoints", sent[7])
	}
	if want := `{"auto_save":true,"checkpoint_id":"c-1","game_id":"g","request_id":"r","save":"event"}`; !strings.HasSuffix(sent[8], want) {
		t.Error("wrong event launch body", sent[8])
	}

	// None of these may reach the server.
	count := len(sent)
	_, noSave := c.Prepare(ctx, "g", "r", LaunchOptions{CheckpointID: "c-1"})
	_, badPoint := c.Prepare(ctx, "g", "r", LaunchOptions{AutoSave: true, CheckpointID: "../x"})
	_, badGame := c.Events(ctx, "..")
	_, badEvent := c.PreviewEvent(ctx, "g", "a/b")
	_, badDigest := c.ApplyEvent(ctx, "g", "e", strings.Repeat("A", 64))
	badBackup := c.RestoreBackup(ctx, "g", strings.Repeat("a", 65))
	_, badSave := c.Checkpoints(ctx, "g", "other")
	_, badLaunch := c.Prepare(ctx, "g", "r", LaunchOptions{Save: "other"})
	for i, err := range []error{noSave, badPoint, badGame, badEvent, badDigest, badBackup, badSave, badLaunch} {
		if !errors.Is(err, errCatalogResponse) {
			t.Error(i, err)
		}
	}
	if len(sent) != count {
		t.Error("sent an invalid request")
	}
}

func TestCatalogEventReplies(t *testing.T) {
	var reply string
	status := http.StatusOK
	c := testCatalog(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, reply)
	})
	ctx := t.Context()
	at := `"created_at":"2026-12-30T14:05:00Z"`
	preview := func(title, change, collect string) string {
		return `{"digest":"` + testDigest + `","title":"` + title + `","changes":["` + change + `"],"collect":"` + collect + `"}`
	}
	long := strings.Repeat("x", 201)
	// The longest texts count characters, not bytes.
	full := func(n int) string { return strings.Repeat("é", n) }
	points := func() error { _, err := c.Checkpoints(ctx, "g", MainSave); return err }
	events := func() error { _, err := c.Events(ctx, "g"); return err }
	previews := func() error { _, err := c.PreviewEvent(ctx, "g", "e"); return err }
	for name, call := range map[string]struct {
		reply string
		run   func() error
	}{
		"no list":    {`{}`, points},
		"long name":  {`{"checkpoints":[{"id":"c","kind":"auto","name":"` + long[:41] + `",` + at + `}]}`, points},
		"kind":       {`{"checkpoints":[{"id":"c","kind":"other",` + at + `}]}`, points},
		"no time":    {`{"checkpoints":[{"id":"c","kind":"auto"}]}`, points},
		"event id":   {`{"events":[{"id":"a/b","title":"T"}]}`, events},
		"control":    {`{"events":[{"id":"e","title":"a\u0007"}]}`, events},
		"many items": {`{"events":[` + strings.Repeat(`{"id":"e","title":"T"},`, 256) + `{"id":"e","title":"T"}]}`, events},
		"title":      {preview(long[:61], "a", "b"), previews},
		"change":     {preview("t", long[:101], "b"), previews},
		"5 changes":  {strings.Replace(preview("t", "a", "b"), `["a"]`, `["a","a","a","a","a"]`, 1), previews},
		"collect":    {preview("t", "a", ""), previews},
		"long where": {preview("t", "a", long[:121]), previews},
		"event":      {`{"events":[{"id":"e","title":"` + long[:61] + `"}]}`, events},
		"detail":     {`{"events":[{"id":"e","title":"T","detail":"` + long[:81] + `"}]}`, events},
		"apply":      {`{"collect":"` + long[:121] + `","backup_id":"b"}`, func() error { _, err := c.ApplyEvent(ctx, "g", "e", testDigest); return err }},
		"reason":     {`{"backups":[{"id":"b",` + at + `,"reason":"secret"}]}`, func() error { _, err := c.SaveBackups(ctx, "g"); return err }},
	} {
		reply = call.reply
		if err := call.run(); !errors.Is(err, errCatalogResponse) {
			t.Error(name, err)
		}
	}

	reply = strings.Replace(preview(full(60), full(100), full(120)), `["`+full(100)+`"]`,
		`["`+full(100)+`","`+full(100)+`","`+full(100)+`","`+full(100)+`"]`, 1)
	if err := previews(); err != nil {
		t.Error("longest preview", err)
	}
	reply = `{"events":[{"id":"e","title":"` + full(60) + `","detail":"` + full(80) + `"}]}`
	if err := events(); err != nil {
		t.Error("longest event", err)
	}

	for group, want := range map[string]EventGroup{
		`"tickets"`: EventTickets, `"pokemon"`: EventPokemon, `"eggs"`: EventEggs,
		`"Eggs"`: "", `"berries"`: "", `""`: "", `null`: "", `7`: "", `["eggs"]`: "", `{"a":1}`: "",
	} {
		reply = `{"events":[{"id":"e","title":"T","group":` + group + `}]}`
		if list, err := c.Events(ctx, "g"); err != nil || len(list.Events) != 1 || list.Events[0].Group != want {
			t.Error("group", group, list, err)
		}
	}
	reply = `{"events":[` + strings.Repeat(`{"id":"e","title":"T","group":"pokemon"},`, 57) + `{"id":"e","title":"T"}]}`
	if list, err := c.Events(ctx, "g"); err != nil || len(list.Events) != 58 || list.Events[57].Group != "" {
		t.Error("mixed list", list, err)
	}

	// Another success is not a finished change.
	for _, other := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted} {
		status, reply = other, ""
		if err := c.RestoreBackup(ctx, "g", "b"); !errors.Is(err, errCatalogResponse) {
			t.Error("restore", other, err)
		}
	}
	for _, other := range []int{http.StatusCreated, http.StatusAccepted} {
		status, reply = other, preview("t", "a", "b")
		if err := previews(); !errors.Is(err, errCatalogResponse) {
			t.Error("preview", other, err)
		}
		reply = `{"collect":"c","backup_id":"b"}`
		if _, err := c.ApplyEvent(ctx, "g", "e", testDigest); !errors.Is(err, errCatalogResponse) {
			t.Error("apply", other, err)
		}
	}

	status, reply = http.StatusNotFound, "404 page not found"
	if _, err := c.Events(ctx, "g"); !errors.Is(err, ErrNoRoute) {
		t.Error(err)
	}
	status = http.StatusConflict
	for _, code := range []string{"checkpoint_missing", "core_mismatch", "checkpoint_limit", "checkpoints_unavailable",
		"session_busy", "event_applied", "save_changed", "save_missing", "event_missing", "backup_missing",
		"game_missing", "save_unsupported", "events_unavailable", "invalid_request", "host_offline"} {
		reply = `{"error":"` + code + `","detail":"test-secret"}`
		if err := c.RestoreBackup(ctx, "g", "b"); catalogErrors[code] == nil || err != catalogErrors[code] {
			t.Error(code, err)
		}
	}
}

func TestCatalogSaveProblems(t *testing.T) {
	var code string
	var status int
	c := testCatalog(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, `{"error":"`+code+`","message":"server text"}`)
	})
	for _, problem := range []struct {
		code   string
		status int
		want   string
	}{
		{"pc_full", http.StatusConflict, "The PC boxes are full. Make room in the game, save and quit."},
		{"key_items_full", http.StatusConflict, "Key Items is full. Make room in the game, save and quit."},
		{"gift_waiting", http.StatusConflict, "A gift is still being delivered. Continue the game, save and quit."},
		{"gift_slots_full", http.StatusConflict, "Too many gifts are waiting. Collect one in the game, save and quit."},
		{"save_first", http.StatusConflict, "Continue the game, save normally and quit. Then try again."},
		{"emerald_save_unsupported", http.StatusUnprocessableEntity, "The game's save could not be used. Continue the game, save normally and quit."},
	} {
		code, status = problem.code, problem.status
		_, preview := c.PreviewEvent(t.Context(), "g", "e")
		_, apply := c.ApplyEvent(t.Context(), "g", "e", testDigest)
		for _, err := range []error{preview, apply} {
			if err == nil || err.Error() != problem.want {
				t.Error(code, err)
			}
		}
	}
}

// A failed lookup shows its reason on one line, which the page does not wrap.
func TestCatalogErrorsFitOneLine(t *testing.T) {
	fonts, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	for code, reason := range catalogErrors {
		if width := fonts.Width(theme.StatusSize, reason.Error()); width > theme.Right-theme.Left {
			t.Errorf("%s is %d wide", code, width)
		}
	}
}
