package app

import (
	"fmt"
	"image"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

// Two of these at once leave a line that says so.
const oneAtATime = `cd "$(dirname "$0")"
mkdir running 2>/dev/null || echo "two $*" >> calls
trap 'rmdir running; exit 0' TERM
echo "$*" >> calls
end() { rmdir running; exit "$1"; }
for i in $(cat wait); do sleep .02; done
case "$1" in
list) cat apps; cat fails >&2; end $(cat code) ;;
pair) [ -f pairs ] && { : > fails; echo 0 > code; }; end 0 ;;
stream) cat streamlog >&2; end $(cat streamcode) ;;
esac
`

// Any keys at any moment, over apps, failures and pairing. Only what had the
// focus starts, never two at once, and Back always leads out.
func TestAnyOrderOfWolfKeys(t *testing.T) {
	var streams, pairs atomic.Int32
	t.Run("seeds", func(t *testing.T) {
		for seed := range uint64(8) {
			t.Run(fmt.Sprint(seed), func(t *testing.T) {
				t.Parallel()
				stream, pair := anyWolfOrder(t, seed)
				streams.Add(int32(stream))
				pairs.Add(int32(pair))
			})
		}
	})
	if streams.Load() < 3 || pairs.Load() < 3 {
		t.Error("only", streams.Load(), "apps and", pairs.Load(), "pairings started")
	}
}

func anyWolfOrder(t *testing.T, seed uint64) (streams, pairs int) {
	random := rand.New(rand.NewPCG(seed, 11))
	bold, err := text.NewBold()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"Desktop", "Steam", "Firefox", "Kodi", "Lutris", "Heroic", "Pegasus", "Dolphin", "Chess"}[:3+6*int(seed%2)]
	r, g := newWolf(t, map[string]string{"apps": strings.Join(names, "\n") + "\n", "fails": "", "streamlog": "", "wait": "1"})
	if err := os.WriteFile(filepath.Join(r.dir, "moonlight-qt"), []byte("#!/bin/sh\n"+oneAtATime), 0700); err != nil {
		t.Fatal(err)
	}
	if seed%4 > 1 {
		r.put("code", "1")
		r.put("fails", unpairedList)
	}
	begin := func() { r = startPages(t, r, g.wolfWaits(), g.wolfApps) }
	begin()
	var log []string
	var pressed []*image.RGBA // what an OK was for
	seen := 0
	check := func() {
		calls := r.asked()
		for ; seen < len(calls); seen++ {
			call := calls[seen]
			if strings.HasPrefix(call, "two ") {
				t.Fatal("two at once:", call, log)
			}
			if strings.HasPrefix(call, "pair ") {
				pairs++
			}
			if !strings.HasPrefix(call, "stream ") {
				continue
			}
			streams++
			name, found := call[strings.LastIndex(call, " ")+1:], false
			for _, screen := range pressed {
				for _, size := range []int{128, 112, 96, 76} {
					y := theme.EventMetaY + theme.EventTitleLead + size
					found = found || written(bold, size, screen, y, y+1, theme.Left, theme.Text, name)
				}
			}
			if !found {
				t.Fatalf("%q was not on screen at any of %d OKs\n%v", call, len(pressed), log)
			}
		}
	}
	keys := []input.Kind{input.Right, input.Left, input.Down, input.Up, input.OK, input.OK, input.OK, input.OK, input.Stop, input.Back, input.Home}
	for range 60 {
		step := random.IntN(16)
		if step < len(keys) {
			log = append(log, fmt.Sprint(keys[step]))
			if keys[step] == input.OK {
				pressed = append(pressed, r.screen.Snapshot(display.Bounds()))
			}
			r.actions <- input.Action{Kind: keys[step], At: time.Now()}
		} else {
			log = append(log, fmt.Sprint("change ", step))
			switch step {
			case 11:
				r.put("streamcode", fmt.Sprint(random.IntN(2)*3))
			case 12:
				r.put("wait", []string{"", "1", "1 2 3 4 5 6 7 8"}[random.IntN(3)])
			case 13:
				r.put("pairs", "")
			case 14:
				r.drop("pairs")
				r.put("code", fmt.Sprint(random.IntN(2)))
				r.put("fails", []string{unpairedList, "Failed to connect to wolf\n"}[random.IntN(2)])
			case 15:
				// A game that ended still holds its turn for a moment.
				if g.turn.take(t.Context()) == nil {
					time.AfterFunc(time.Duration(random.IntN(150))*time.Millisecond, g.turn.leave)
				}
			}
		}
		time.Sleep(time.Duration(random.IntN(120)) * time.Millisecond)
		check()
		select {
		case err := <-r.done:
			if err != nil {
				t.Fatal(err)
			}
			g.settle(quitLimit)
			begin()
		default:
		}
	}
	for limit := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		check()
		if len(r.actions) == 0 {
			r.actions <- input.Action{Kind: input.Back}
		}
		select {
		case err := <-r.done:
			if err != nil {
				t.Fatal(err)
			}
			g.settle(quitLimit)
			if g.turn.take(t.Context()) != nil || len(g.turn) != 1 {
				t.Error("the turn is lost")
			}
			return streams, pairs
		default:
		}
		if time.Now().After(limit) {
			t.Fatal("no way out", log)
		}
	}
}
