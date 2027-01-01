package games

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	pairBegins = "00:00:00 - SDL Info (0): Compiled with SDL 2.32.4"
	pairWaits  = "00:00:01 - Qt Info: Pairing with server generation: 7"
	pairPassed = `00:00:09 - Qt Info: Executing request: "https://192.0.2.7:47984/pair?uniqueid=0&devicename=roth&updateState=1&phrase=pairchallenge"`
	pairStale  = `00:00:01 - Qt Warning: "pair" request failed with error: QNetworkReply::ProtocolInvalidOperationError`
	stays      = "exec sleep 30\n" // with a window that nobody sees
)

// Moonlight waits for an OK at every end. Each has to stop it, in its own way.
func TestPairTellsWhatWentWrong(t *testing.T) {
	again := `if [ -f "$0.again" ]; then ` + "\n" + logged(pairBegins, pairWaits, pairPassed) + stays + "fi\n: > \"$0.again\"\n"
	for name, tc := range map[string]struct {
		script string
		want   error
		steps  string
	}{
		"right PIN":       {logged(pairBegins, pairWaits, pairPassed) + stays, nil, "waits over"},
		"wrong PIN":       {logged(pairBegins, pairWaits, "Incorrect PIN") + stays, ErrPairRefused, "waits over"},
		"refused":         {logged(pairBegins, pairWaits, "Failed pairing at stage #1") + stays, ErrPairRefused, "waits over"},
		"refused at last": {logged(pairBegins, pairWaits, pairPassed, "Failed pairing at stage #5") + stays, ErrPairRefused, "waits over"},
		"in use":          {logged(pairBegins, pairWaits, "Server likely already pairing") + stays, ErrPairRefused, "waits over"},
		"another host":    {logged(pairBegins, pairWaits, "MITM detected") + stays, ErrPairRefused, "waits over"},
		"another error":   {logged(pairBegins, pairWaits, "00:00:02 - Qt Warning: Request failed: 500 no") + "sleep 1\n" + logged(pairPassed) + stays, nil, "waits over"},
		"refused late":    {logged(pairBegins, pairWaits, pairPassed) + "sleep .3\n" + logged(pairStale) + stays, ErrPairRefused, "waits over"},
		"known host":      {"[ $1 = list ] && echo Steam && exit 0\n" + logged(pairBegins) + stays, nil, ""},
		"connection":      {logged(pairBegins, pairWaits) + "sleep 1\n" + logged(pairStale) + stays, ErrPairRefused, "waits over"},
		"no host":         {logged(pairBegins, "00:00:02 - Qt Warning: Request failed: 404 no") + stays, ErrHostOffline, ""},
		"nobody types":    {logged(pairBegins, pairWaits) + stays, ErrPINExpired, "waits over"},
		"no log":          {stays, ErrPINExpired, "waits over"},
		"leftover":        {again + logged(pairBegins, pairWaits, pairStale) + stays, nil, "waits over"},
		"only leftovers":  {logged(pairBegins, pairWaits, pairStale) + stays, ErrPairRefused, "waits"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := fakeClient(t, tc.script, func(func() error) error {
				t.Error("gave the screen away")
				return nil
			})
			client.failedLimit, client.knownLimit = 200*time.Millisecond, 2*time.Second
			client.seekLimit, client.saveLimit, client.staleLimit, client.pairLimit = 4*time.Second, time.Second, 4*time.Second, 15*time.Second
			switch name {
			case "nobody types", "no log":
				client.seekLimit, client.pairLimit = 4*time.Second, 500*time.Millisecond
				if name == "no log" {
					client.seekLimit = 300 * time.Millisecond
				}
			case "no host", "known host":
				client.seekLimit = time.Second
			case "connection":
				client.staleLimit = 200 * time.Millisecond
			}
			began := time.Now()
			defer func() {
				if took := time.Since(began); took > 20*time.Second {
					t.Error("waited for nobody for", took)
				}
			}()
			var steps []string
			err := client.Pair(t.Context(), WolfHost, PairSteps{
				Waits: func(pin string, until time.Time) {
					if left := time.Until(until); left <= 0 || left > client.pairLimit {
						t.Error("the PIN works for", left)
					}
					steps = append(steps, "waits")
				},
				Over: func() { steps = append(steps, "over") },
			})
			if err != tc.want || strings.Join(steps, " ") != tc.steps {
				t.Errorf("Pair = %v after %q. Want %v after %q", err, steps, tc.want, tc.steps)
			}
		})
	}
}

// The last request may take five seconds, and only then the pairing is saved.
func TestPairWaitsForASlowAnswer(t *testing.T) {
	t.Parallel()
	client := fakeClient(t, logged(pairBegins, pairWaits, pairPassed)+"sleep 5\n: > \"$0.saved\"\n"+stays, nil)
	if err := client.Pair(t.Context(), WolfHost, PairSteps{Waits: nobody, Over: func() {}}); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(client.options.Executable + ".saved"); err != nil {
		t.Error("Moonlight could not save the pairing")
	}
}

// The limit of the PIN and the last request can come together. Then the PIN was
// in time.
func TestPairInTheLastMoment(t *testing.T) {
	for range 8 {
		client := fakeClient(t, logged(pairBegins, pairWaits, pairPassed)+": > \"$0.logged\"\n"+stays, nil)
		client.pairLimit, client.saveLimit = 10*time.Millisecond, 50*time.Millisecond
		err := client.Pair(t.Context(), WolfHost, PairSteps{Waits: func(_ string, until time.Time) {
			// The reader of the log may get no turn for a while.
			for {
				if _, err := os.Stat(client.options.Executable + ".logged"); err == nil && time.Now().After(until) {
					break
				}
				time.Sleep(time.Millisecond)
			}
			time.Sleep(50 * time.Millisecond)
		}, Over: func() {}})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func nobody(string, time.Time) {}

// The PIN is on the TV and in the command, and nowhere else.
func TestPINStaysOutOfTheLog(t *testing.T) {
	var written bytes.Buffer
	log.SetOutput(&written)
	defer log.SetOutput(os.Stderr)
	seen := map[string]bool{}
	for range 5 {
		dir := t.TempDir()
		t.Setenv("TEST_CALL", filepath.Join(dir, "call"))
		client := fakeClient(t, unseen+`[ "$SDL_VIDEODRIVER $SDL_AUDIODRIVER" = 'dummy dummy' ] || exit 16
echo "$*" > "$TEST_CALL"
`+logged(pairBegins, pairWaits, "Incorrect PIN")+stays, nil)
		client.failedLimit = 10 * time.Millisecond
		var shown string
		err := client.Pair(t.Context(), WolfHost, PairSteps{Waits: func(pin string, _ time.Time) { shown = pin }, Over: func() {}})
		if !regexp.MustCompile(`^\d{4}$`).MatchString(shown) {
			t.Fatalf("the PIN has %d letters, and Pair gives %v", len(shown), err)
		}
		call, _ := os.ReadFile(filepath.Join(dir, "call"))
		if string(call) != "pair --pin "+shown+" -- wolf.example\n" {
			t.Error("Moonlight got something else")
		}
		if strings.Contains(fmt.Sprint(err), shown) || strings.Contains(written.String(), shown) {
			t.Error("the PIN came out")
		}
		seen[shown] = true
	}
	if len(seen) < 2 {
		t.Error("the PIN is always the same")
	}
}

func TestPairIsCancelled(t *testing.T) {
	client := fakeClient(t, logged(pairBegins, pairWaits)+stays, nil)
	ctx, cancel := context.WithCancel(t.Context())
	err := client.Pair(ctx, WolfHost, PairSteps{Waits: func(string, time.Time) {
		if _, err := client.Apps(t.Context()); err != ErrBusy {
			t.Error("Apps beside a pairing:", err)
		}
		cancel()
	}, Over: func() {}})
	if err != context.Canceled {
		t.Fatalf("Pair = %v", err)
	}
	client.options.Executable += "-uninstalled"
	if err := client.Pair(t.Context(), WolfHost, PairSteps{Waits: nobody, Over: func() {}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Pair = %v", err)
	}
}

// Only the host knows if it worked.
func TestPairedAsksTheHost(t *testing.T) {
	for name, want := range map[string]error{"paired": nil, "unknown": ErrNotPaired} {
		client := fakeClient(t, `[ "$QT_QPA_PLATFORM" = offscreen ] && [ "$*" = 'list -- wolf.example' ] || exit 18
[ `+name+` = paired ] && echo Steam && exit 0
echo 'Please open Moonlight to pair before retrieving games list.' >&2
exit 1
`, nil)
		if _, err := client.Paired(t.Context(), WolfHost); !errors.Is(err, want) {
			t.Errorf("%s: Paired = %v", name, err)
		}
	}
}
