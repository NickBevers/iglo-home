package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

const unpairedList = "Computer wolf has not been paired. Please open Moonlight to pair before retrieving games list.\n"

func unpaired() map[string]string {
	return map[string]string{"apps": "Desktop\nSteam\n", "code": "1", "fails": unpairedList}
}

func TestPairWithWolf(t *testing.T) {
	for name, tc := range map[string]struct {
		files map[string]string
		title string
		says  string
		after string // OK on that page
	}{
		"paired":  {map[string]string{"pairs": ""}, "This TV is paired", "Wolf has 2 apps for you.", "Desktop"},
		"one app": {map[string]string{"pairs": "", "apps": "Steam\n"}, "This TV is paired", "Wolf has 1 app for you.", "Steam"},
		"no app":  {map[string]string{"pairs": "", "apps": ""}, "This TV is paired", "Wolf has no apps yet.", "No apps yet"},
		"wrong":   {map[string]string{"pairfails": "00:00:01 - Qt Info: Incorrect PIN\n"}, "Pairing did not work", "The PIN was not right, or the pairing was stopped in", ""},
		"closed":  {nil, "Pairing did not work", "The PIN was not right, or the pairing was stopped in", ""},
		"no host": {map[string]string{"pairfails": "00:00:01 - Qt Info: Failed to connect to wolf\n"}, "Wolf does not answer", "Start gaming in Iglo-OS. Then try again.", ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := unpaired()
			for name, data := range tc.files {
				files[name] = data
			}
			r := startWolf(t, files)
			r.wait("Pair this TV with Wolf")
			r.ok()
			r.wait(tc.title)
			if !r.says(tc.says) {
				t.Error("does not say how it went")
			}
			lists := r.count("list")
			if r.ok(); tc.after != "" {
				r.wait(tc.after)
				if r.count("list") != lists {
					t.Error("asked Wolf again for a list that was there")
				}
			} else {
				waitFor(t, "one more PIN", func() bool { return r.count("pair") == 2 })
				r.wait(tc.title)
			}
			r.finishAll()
		})
	}
}

// Back ends the PIN page of Moonlight. Wolf decides if this TV is paired.
func TestStopPairing(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("slow", "")
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.count("pair") == 1 })
	if !r.titled("Looking for Wolf") {
		t.Error("the page under Moonlight does not say what comes")
	}
	r.drop("slow")
	r.actions <- input.Action{Kind: input.Back}
	r.wait("Pair this TV with Wolf")
	waitFor(t, "that it stopped", func() bool { return r.says("You stopped the pairing. This TV is not paired yet.") })

	r.put("slow", "")
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.count("pair") == 2 })
	r.drop("slow")
	r.drop("fails")
	r.put("code", "0") // it worked just before Back
	r.actions <- input.Action{Kind: input.Back}
	r.wait("This TV is paired")
	r.finishAll()
}

// The check can take long. Back leaves it, and Home leaves the PIN.
func TestLeavePairing(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("slow", "")
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.count("pair") == 1 })
	r.actions <- input.Action{Kind: input.Back}
	waitFor(t, "the check", func() bool { return r.titled("Checking with Wolf") })
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)

	r = startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("slow", "")
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.count("pair") == 1 })
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// An app that finds out that Wolf forgot this TV leads to the pairing.
func TestAppOfAForgottenTV(t *testing.T) {
	r := startWolf(t, map[string]string{"streamfails": "00:00:01 - Qt Info: Computer wolf has not been paired. Please open Moonlight to pair before streaming.\n"})
	r.wait("Desktop")
	r.ok()
	r.wait("Pair this TV with Wolf")
	r.finishAll()
}

// The second host gets its own steps and its own address.
func TestPairWithTheHostOfTheGames(t *testing.T) {
	r, g := newWolf(t, unpaired())
	client, err := games.New(games.Options{Host: "wolf", DirectHost: "other:48989", Executable: filepath.Join(r.dir, "moonlight-qt")})
	if err != nil {
		t.Fatal(err)
	}
	g.client = client
	r = startPages(t, r, nil, func(context.Context) (catalogPage, error) {
		return pairing{g: g, host: games.GameHost}.steps(""), nil
	})
	r.wait("Pair this TV for games")
	r.put("pairs", "")
	r.ok()
	r.wait("This TV is paired")
	for _, call := range r.asked() {
		if !strings.HasSuffix(call, " -- other:48989") {
			t.Error("asked", call)
		}
	}
	r.finishAll()
}

type lockable struct {
	games.Catalog
	open atomic.Bool
}

func (l *lockable) Systems(ctx context.Context) ([]games.System, error) {
	if !l.open.Load() {
		return nil, games.ErrTVToken
	}
	return l.Catalog.Systems(ctx)
}

// Without access Games says what to do. The Wolf apps stay within reach.
func TestNoAccessToTheGames(t *testing.T) {
	const title, more = "This TV has no", "The games service does not accept the token of this"
	r, g := newWolf(t, nil)
	service := &lockable{Catalog: testShelf(3)}
	g.catalog = service
	r = startPages(t, r, nil, g.consoles)
	r.wait(title)
	if !r.says(more) {
		t.Error("does not say why")
	}
	r.tap(input.Right)
	r.ok()
	r.wait("Desktop")
	r.actions <- input.Action{Kind: input.Back}
	r.wait(title)
	r.tap(input.Left)
	r.ok() // Refresh, and still no access
	r.wait(title)
	service.open.Store(true)
	r.ok()
	waitFor(t, "the consoles", func() bool { return !r.titled(title) })
	r.finishAll()

	r, g = newWolf(t, nil)
	g.catalog = games.Locked{}
	r = startPages(t, r, nil, g.consoles)
	r.wait(title)
	if !r.says("Iglo Home has no token file that it can use.") {
		t.Error("does not say that the file is the problem")
	}
	r.finishAll()
}

func TestGamesNotSetUp(t *testing.T) {
	r, g := newWolf(t, nil)
	r = startPages(t, r, nil, func(context.Context) (catalogPage, error) { return g.notSetUp(), nil })
	r.wait("Games are not set up")
	r.tap(input.OK, input.Down)
	regular, err := text.New()
	if err != nil {
		t.Fatal(err)
	}
	screen := r.screen.Snapshot(display.Bounds())
	if !written(regular, theme.GameWordsStepSize, screen, theme.EventMetaY, theme.Height, theme.Left+theme.GameWordsStepLeft, theme.Text, "A Wolf address, for its apps.") {
		t.Error("does not say what the settings need")
	}
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)
}
