package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	imagedisplay "github.com/NickBevers/iglo-home/internal/display/image"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// wolfRun is a catalogue on the Wolf apps with a script for Moonlight. The
// script reads what the test puts in its folder.
type wolfRun struct {
	eventRun
	dir string
}

const wolfScript = `cd "$(dirname "$0")"
echo "$*" >> calls
case "$1" in
list) [ -f slow ] && sleep 30; cat apps; [ -f fails ] && cat fails >&2; exit $(cat code) ;;
pair) [ -f slow ] && exec sleep 30; echo "Pairing with server generation: 7" >&2; [ -f asks ] && exec sleep 30
	[ -f pairs ] && { rm fails; echo 0 > code; }; cat pairfails >&2; exit $(cat paircode) ;;
stream) [ -f streamlog ] && cat streamlog >&2; [ -f stays ] && exec sleep 30; cat streamfails >&2; exit $(cat streamcode) ;;
esac
`

func (r wolfRun) put(name, data string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(data), 0600); err != nil {
		r.t.Fatal(err)
	}
}

func (r wolfRun) drop(name string) { _ = os.Remove(filepath.Join(r.dir, name)) }

func (r wolfRun) asked() []string {
	data, _ := os.ReadFile(filepath.Join(r.dir, "calls"))
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (r wolfRun) count(word string) (count int) {
	for _, call := range r.asked() {
		if strings.HasPrefix(call, word+" ") {
			count++
		}
	}
	return count
}

func newWolf(t *testing.T, files map[string]string) (wolfRun, gamesScreen) {
	t.Helper()
	r := wolfRun{eventRun{t: t}, t.TempDir()}
	for name, data := range map[string]string{"apps": "Desktop\nSteam\nFirefox\n", "code": "0", "paircode": "0", "pairfails": "", "streamcode": "0", "streamfails": "Quit event received\n"} {
		r.put(name, data)
	}
	for name, data := range files {
		r.put(name, data)
	}
	path := filepath.Join(r.dir, "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+wolfScript), 0700); err != nil {
		t.Fatal(err)
	}
	client, err := games.New(games.Options{Host: "wolf", Executable: path})
	if err != nil {
		t.Fatal(err)
	}
	return r, gamesScreen{client: client, turn: make(gameTurn, 1), memory: &gameMemory{}}
}

func startWolf(t *testing.T, files map[string]string) wolfRun {
	t.Helper()
	r, g := newWolf(t, files)
	return startPages(t, r, g.wolfWaits(), g.wolfApps)
}

// startPages opens the catalogue on root. opening shows while that loads.
func startPages(t *testing.T, r wolfRun, opening *catalogPage, root catalogLoader) wolfRun {
	screen := &eventDisplay{catalogPaintDisplay: &catalogPaintDisplay{Display: imagedisplay.New(), fullFrames: make(chan struct{}, 10000)}}
	r.eventRun = eventRun{t: t, screen: screen.catalogPaintDisplay, shown: screen, actions: make(chan input.Action, 40), done: make(chan error, 1), home: make(chan bool, 1)}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go func() {
		home, err := (catalogContext{display: screen, frame: image.NewRGBA(display.Bounds()), actions: r.actions, opening: opening}).run(ctx, "Games", root)
		r.home <- home
		r.done <- err
	}()
	return r
}

// titled looks for a large heading in any of its sizes.
func (r wolfRun) titled(name string) bool {
	bold, err := text.NewBold()
	if err != nil {
		r.t.Fatal(err)
	}
	screen := r.screen.Snapshot(image.Rect(0, 0, theme.Width, theme.GameTileTop))
	for _, size := range []int{128, 112, 96, 76, 54} {
		y := theme.EventMetaY + theme.EventTitleLead + size
		if written(bold, size, screen, y, y+1, theme.Left, theme.Text, name) {
			return true
		}
	}
	return false
}

func (r wolfRun) wait(name string) {
	r.t.Helper()
	waitFor(r.t, name, func() bool { return r.titled(name) })
	r.rest()
}

func (r wolfRun) says(line string) bool {
	return r.writtenIn(theme.GameWordsSize, theme.EventMetaY, theme.GameTileTop, theme.Left, theme.EventMuted, line)
}

// stopped looks for the line under the name of an app.
func (r wolfRun) stopped() bool { return r.under(theme.Pending, "The app stopped by itself") }

func (r wolfRun) headline(line string) bool { return r.under(theme.Text, line) }

func (r wolfRun) under(ink color.RGBA, line string) bool {
	bold, err := text.NewBold()
	if err != nil {
		r.t.Fatal(err)
	}
	return written(bold, theme.GameProblemSize, r.screen.Snapshot(display.Bounds()), theme.EventMetaY, theme.GameTileTop, theme.Left, ink, line)
}

// An app returns to its place. Nothing asks Wolf for the list again.
func TestWolfAppKeepsItsPlace(t *testing.T) {
	r := startWolf(t, map[string]string{"stays": ""})
	r.wait("Desktop")
	r.tap(input.Right)
	r.wait("Steam")
	page := r.screen.Snapshot(image.Rect(0, theme.EventMetaY, theme.Width, theme.Height))
	for n, key := range []input.Action{{Kind: input.Home}, {Kind: input.Stop}, {Kind: input.HomeHeld, Source: input.ControllerMode}} {
		r.ok()
		waitFor(t, "the stream", func() bool { return r.count("stream") == n+1 })
		r.actions <- input.Action{Kind: input.Home, Source: input.ControllerMode}
		r.actions <- key
		waitFor(t, "the same page", func() bool {
			return bytes.Equal(r.screen.Snapshot(page.Rect).Pix, page.Pix)
		})
		r.rest()
	}
	if last := r.asked()[len(r.asked())-1]; !strings.Contains(last, "Steam") || r.count("list") != 1 {
		t.Error(r.asked())
	}
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)
}

// An app that stops says so beside its name, and only there.
func TestWolfAppThatStops(t *testing.T) {
	r := startWolf(t, map[string]string{"streamcode": "3", "streamfails": ""})
	r.wait("Desktop")
	r.ok()
	waitFor(t, "why the app stopped", r.stopped)
	r.rest()
	r.ok() // Try again
	waitFor(t, "the second stream", func() bool { return r.count("stream") == 2 })
	waitFor(t, "why the app stopped", r.stopped)
	r.rest()
	r.tap(input.Right)
	r.wait("Steam")
	if r.stopped() {
		t.Error("another app has the problem")
	}
	r.tap(input.Left)
	r.wait("Desktop")
	if r.stopped() {
		t.Error("the problem came back")
	}
	r.put("streamcode", "0")
	r.ok()
	waitFor(t, "the third stream", func() bool { return r.count("stream") == 3 })
	r.wait("Desktop")
	r.finishAll()
}

// A lost connection is no fault of the app, and that can still be open.
func TestWolfAppIsLost(t *testing.T) {
	r := startWolf(t, map[string]string{"streamfails": "Received first video packet\nConnection terminated: -1\nQuit event received\n"})
	r.wait("Desktop")
	r.ok()
	waitFor(t, "why the app is gone", func() bool { return r.under(theme.Pending, "The connection was lost") })
	r.finishAll()
}

func TestWolfPagesWithoutApps(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		title string
		says  string
	}{
		"none":     {map[string]string{"apps": ""}, "No apps yet", "Wolf has nothing to stream. Add an app there, then"},
		"no host":  {map[string]string{"apps": "", "code": "1", "fails": "Failed to connect to wolf\n"}, "Wolf does not answer", "Start gaming in Iglo-OS, then refresh."},
		"strange":  {map[string]string{"apps": "", "code": "7"}, "This TV cannot read", "Refresh. If it stays, update Iglo Home or Wolf."},
		"unpaired": {map[string]string{"apps": "", "code": "1", "fails": "Computer wolf has not been paired. Please open Moonlight to pair before retrieving games list.\n"}, "Pair this TV with Wolf", "You do this once. After that Wolf knows this TV."},
	} {
		t.Run(name, func(t *testing.T) {
			r := startWolf(t, tc.files)
			r.wait(tc.title)
			if !r.says(tc.says) {
				t.Error("no advice")
			}
			if name == "unpaired" {
				r.finishAll()
				return
			}
			r.put("apps", "Steam\n")
			r.put("code", "0")
			r.drop("fails")
			r.ok()
			r.wait("Steam")
			r.finishAll()
		})
	}
}

// The words of a load come with time. Back ends it at any moment.
func TestWolfTellsThatItLooks(t *testing.T) {
	r := startWolf(t, map[string]string{"slow": ""})
	began := time.Now()
	waitFor(t, "what it does", func() bool { return r.titled("Looking for your apps") })
	if took := time.Since(began); took < theme.GameLoadingAfter/2 {
		t.Error("said at once, after", took)
	}
	const long = "Wolf can take up to 40 seconds to answer."
	if r.says(long) {
		t.Error("says too soon that it takes long")
	}
	waitFor(t, long, func() bool { return r.says(long) })
	if took := time.Since(began); took < theme.GameLoadingLong-theme.GameLoadingAfter {
		t.Error("says that it takes long after", took)
	}
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)
}

// Eight apps need a grid. Up from its first line leads to the header.
func TestWolfGrid(t *testing.T) {
	var names []string
	for i := range 20 {
		names = append(names, fmt.Sprint("App ", string(rune('A'+i))))
	}
	r := startWolf(t, map[string]string{"apps": strings.Join(names, "\n") + "\n", "stays": ""})
	r.wait("App A")
	r.tap(input.Down, input.Right, input.Down, input.Down)
	r.wait("App P")
	r.tap(input.Up)
	r.wait("App I")
	r.ok()
	waitFor(t, "the stream", func() bool { return r.count("stream") == 1 })
	if last := r.asked()[len(r.asked())-1]; !strings.Contains(last, "App I") {
		t.Error(last)
	}
	r.actions <- input.Action{Kind: input.Home}
	r.wait("App I")
	r.tap(input.Up, input.Up, input.OK)
	r.left(true)
}
