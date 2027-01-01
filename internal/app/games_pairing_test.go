package app

import (
	"context"
	"image/color"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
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
		says  string // empty when it goes on to the apps by itself
	}{
		"paired":  {map[string]string{"pairs": ""}, "Desktop", ""},
		"one app": {map[string]string{"pairs": "", "apps": "Steam\n"}, "Steam", ""},
		"no app":  {map[string]string{"pairs": "", "apps": ""}, "No apps yet", ""},
		"wrong":   {map[string]string{"pairfails": "00:00:01 - Qt Info: Incorrect PIN\n"}, "Pairing did not work", "The PIN was not right, or the pairing was stopped in"},
		"closed":  {nil, "Pairing did not work", "The PIN was not right, or the pairing was stopped in"},
		"no host": {map[string]string{"pairfails": "00:00:01 - Qt Info: Failed to connect to wolf\n"}, "Wolf does not answer", "Start gaming in Iglo-OS. Then try again."},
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
			if tc.says == "" {
				if r.count("list") != 2 {
					t.Error("asked Wolf again for a list that was there")
				}
				r.put("apps", "Kodi\n")
				if name == "no app" {
					r.ok() // Refresh, which asks for the apps and not for a PIN
					r.wait("Kodi")
				}
				if r.count("pair") != 1 {
					t.Error("asked for another PIN")
				}
			} else {
				if !r.says(tc.says) {
					t.Error("does not say how it went")
				}
				r.ok()
				waitFor(t, "one more PIN", func() bool { return r.count("pair") == 2 })
				r.wait(tc.title)
			}
			r.finishAll()
		})
	}
}

// shownPIN gives the PIN that Moonlight got, when that is on the page.
func (r wolfRun) shownPIN() string {
	r.t.Helper()
	r.wait("Type this PIN in Iglo-OS")
	call := strings.Fields(r.asked()[len(r.asked())-1])
	if len(call) != 5 || call[0] != "pair" || call[1] != "--pin" {
		r.t.Fatal("no pairing with a PIN")
	}
	bold, err := text.NewBold()
	if err != nil {
		r.t.Fatal(err)
	}
	screen, y := r.screen.Snapshot(display.Bounds()), theme.GamePINTop+theme.GamePINBase
	for i, digit := range call[2] {
		left := theme.Left + i*theme.GamePINPitch + (theme.GamePINWidth-bold.Width(theme.GamePINSize, string(digit)))/2
		if !written(bold, theme.GamePINSize, screen, y, y+1, left, theme.Text, string(digit)) {
			r.t.Error("the page has another PIN")
		}
	}
	return call[2]
}

// The TV draws the PIN, and its scene goes on.
func TestPINPage(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("asks", "")
	before := time.Now()
	r.ok()
	r.shownPIN()
	bold, err := text.NewBold()
	if err != nil {
		t.Fatal(err)
	}
	screen, found := r.screen.Snapshot(display.Bounds()), false
	ink := color.RGBA(gamescene.LookOf(gamescene.Ridge, gamescene.Page).Palette[theme.GameAccent])
	for at := before; !at.After(time.Now().Add(time.Second)); at = at.Add(time.Second) {
		found = found || written(bold, theme.GameWordsSize, screen, theme.GamePINUntil, theme.GamePINUntil+1, theme.Left, ink, "The PIN works until "+at.Add(3*time.Minute).Format("15:04")+".")
	}
	if !found {
		t.Error("does not say until when it works")
	}
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)

	r, g := newWolf(t, unpaired())
	r.put("asks", "")
	r.eventRun = startCatalog(t, catalogContext{musicBackdrop: func() bool { return true }}, func(context.Context) (catalogPage, error) {
		return pairing{g: g}.steps(""), nil
	}, nil)
	waitFor(t, "the steps", func() bool { return r.titled("Pair this TV with Wolf") })
	r.ok()
	waitFor(t, "the PIN", func() bool { return r.titled("Type this PIN in Iglo-OS") })
	for range 3 {
		shown := r.screen.Shown()
		waitFor(t, "a scene that moves", func() bool { return r.screen.Shown().After(shown) })
	}
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
}

// The settings can hold the page for as long as they are open. The pairing goes
// on, and what it said before its end is not shown any more.
func TestPairingBesideTheSettings(t *testing.T) {
	_, g := newWolf(t, map[string]string{"pairs": "", "fails": "", "pairfails": "phrase=pairchallenge\n"})
	news, done := make(chan catalogPage, 1), make(chan error, 1)
	go func() {
		_, err := pairing{g: g}.pair(t.Context(), news)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the pairing waits for the page")
	}
	if page := <-news; page.game.Words.PIN != "" {
		t.Error("shows a PIN that is over")
	}
}

// A PIN typed in the last moment still counts.
func TestExpiredPIN(t *testing.T) {
	for title, files := range map[string]map[string]string{"This PIN has expired": unpaired(), "Desktop": nil} {
		r, g := newWolf(t, files)
		r = startPages(t, r, nil, func(ctx context.Context) (catalogPage, error) {
			return pairing{g: g}.proof(ctx, games.ErrPINExpired)
		})
		r.wait(title)
		if files != nil {
			r.put("asks", "")
			r.ok() // Show a new PIN
			r.shownPIN()
		}
		r.actions <- input.Action{Kind: input.Home}
		r.left(true)
	}
}

// A player who leaves while nothing was shown has not paired anything. Back on
// the PIN is another matter, and there Wolf decides.
func TestStopPairing(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("slow", "")
	r.ok()
	r.wait("Looking for Wolf")
	lists := r.count("list")
	r.actions <- input.Action{Kind: input.Back}
	r.wait("Pair this TV with Wolf")
	if !r.says(pairStopped) || r.count("list") != lists {
		t.Error("the search did not just stop")
	}
	r.drop("slow")

	r.put("asks", "")
	r.ok()
	first := r.shownPIN()
	r.actions <- input.Action{Kind: input.Stop}
	r.wait("Pair this TV with Wolf")
	if !r.says(pairStopped) || r.count("list") != lists+1 {
		t.Error("did not ask Wolf")
	}

	r.ok()
	if second := r.shownPIN(); first == second {
		r.actions <- input.Action{Kind: input.Back}
		r.wait("Pair this TV with Wolf")
		r.ok()
		if r.shownPIN() == first {
			t.Error("the PIN stays the same")
		}
	}
	r.drop("fails")
	r.put("code", "0") // it worked just before Back
	r.actions <- input.Action{Kind: input.Back}
	r.wait("Desktop")
	r.finishAll()
}

// The check can take long. Back leaves it, and Home leaves the PIN. Moonlight
// ends with the page.
func TestLeavePairing(t *testing.T) {
	r := startWolf(t, unpaired())
	r.wait("Pair this TV with Wolf")
	r.put("asks", "")
	r.ok()
	r.shownPIN()
	r.put("slow", "")
	r.actions <- input.Action{Kind: input.Back}
	r.wait("Checking with Wolf")
	r.actions <- input.Action{Kind: input.Back}
	r.left(false)

	r, g := newWolf(t, unpaired())
	r = startPages(t, r, nil, g.wolfApps)
	r.wait("Pair this TV with Wolf")
	r.put("asks", "")
	r.ok()
	r.shownPIN()
	r.actions <- input.Action{Kind: input.Home}
	r.left(true)
	began := time.Now()
	g.settle(20 * time.Second)
	if took := time.Since(began); took > 10*time.Second {
		t.Error("Moonlight still waits for the PIN after", took)
	}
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
	open  atomic.Bool
	asked atomic.Int32
}

func (l *lockable) Systems(ctx context.Context) ([]games.System, error) {
	defer l.asked.Add(1)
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
	asked := service.asked.Load()
	r.ok() // Refresh, and still no access
	// The old page has the same title, and a key for that one does not count.
	waitFor(t, "the answer", func() bool { return service.asked.Load() > asked })
	r.rest()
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
