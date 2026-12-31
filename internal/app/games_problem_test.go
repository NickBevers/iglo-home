package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
	"github.com/NickBevers/iglo-home/internal/games"
	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/theme"
)

// raw is what no page may show.
var raw = []string{"context", "deadline", "exit status", "signal", "moonlight-qt", "EOF", "secret"}

func TestEveryProblemHasWords(t *testing.T) {
	for name, table := range map[string]struct {
		known []knownProblem
		other problem
	}{
		"start": {startProblems, strangeAnswer}, "apps": {appProblems, strangeList}, "pairing": {pairProblems, pairRefused},
	} {
		causes := []error{errors.New("secret"), context.DeadlineExceeded, fmt.Errorf("exit status 3: %w", os.ErrPermission)}
		for _, p := range table.known {
			causes = append(causes, p.cause, fmt.Errorf("secret: %w", p.cause))
		}
		for _, cause := range causes {
			err := tell(cause, table.known, table.other)
			var told *problem
			if !errors.As(err, &told) || !errors.Is(err, cause) {
				t.Fatalf("%s: %v has no words", name, cause)
			}
			if told.headline == "" || told.text == "" || name == "start" && len(told.remedies) == 0 {
				t.Errorf("%s: %v gives %+v", name, cause, told)
			}
			for _, word := range raw {
				if strings.Contains(err.Error(), word) {
					t.Errorf("%s: the page says %q", name, err)
				}
			}
			if strings.ContainsAny(err.Error()+told.more, "\u2013\u2014") || strings.Contains(err.Error(), " - ") {
				t.Errorf("%s: a dash in %q", name, err)
			}
		}
	}
	for _, quiet := range []error{nil, context.Canceled, errReturnHome, errToGame, display.ErrRestore, openPage{title: "next"}} {
		if err := tell(quiet, startProblems, strangeAnswer); fmt.Sprint(err) != fmt.Sprint(quiet) {
			t.Errorf("%v became %v", quiet, err)
		}
	}
}

// moonlight is a client with a script in place of the real program.
func moonlight(t *testing.T, script string) *games.Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	client, err := games.New(games.Options{Host: "wolf", DirectHost: "wolf:48989", Executable: path})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestStreamWithoutPictureSaysSo(t *testing.T) {
	for name, tc := range map[string]struct{ script, says string }{
		"refused": {"echo 'Host returned error: secret' >&2\n", "The picture did not come."},
		"crash":   {"exit 3\n", "The game stopped by itself."},
		"fine":    {"echo 'Quit event received' >&2\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := testExtras()
			g := testGames(t, f)
			g.client = moonlight(t, tc.script)
			r := startVisit(t, f, f, visitOptions{games: &g})
			r.page(input.OK)
			r.expect("checkpoints")
			r.page(input.OK)
			r.expect("launch g auto ", "checkpoints")
			r.rest()
			for _, headline := range []string{"The picture did not come.", "The game stopped by itself."} {
				if got := r.writtenAt(theme.EventMetaY, theme.GamePageCards, theme.Left, theme.Pending, headline); got != (tc.says == headline) {
					t.Errorf("%q on the page is %v", headline, got)
				}
			}
			r.finishAll()
		})
	}
}
