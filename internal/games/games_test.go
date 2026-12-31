package games

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
)

func fakeClient(t *testing.T, script string, handoff func(func() error) error) *Client {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("requires /bin/sh")
	}
	path := filepath.Join(t.TempDir(), "moonlight-qt")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	client, err := New(Options{Host: "wolf.example", Executable: path, DRM: true, Handoff: handoff})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestDirectHost(t *testing.T) {
	for _, host := range []string{"192.0.2.1:48989", "games.local", "wolf-2:48989", "[2001:db8::1]:48989"} {
		if _, err := New(Options{Host: "wolf", DirectHost: host}); err != nil {
			t.Errorf("rejected %q: %v", host, err)
		}
	}
	for _, host := range []string{" ", "https://example.com", "--help", "/tmp/file", "wolf:0", "wolf:65536", "user@wolf", "wolf\nother"} {
		if _, err := New(Options{Host: "wolf", DirectHost: host}); err == nil {
			t.Errorf("accepted %q", host)
		}
	}
}

func TestApps(t *testing.T) {
	client := fakeClient(t, `
[ "$QT_QPA_PLATFORM" = offscreen ] && [ "$*" = 'list -- wolf.example' ] || exit 17
printf '%s\n' '--help' 'A Game "Remastered", 2' 'Pokémon' '' '  Puzzle ' 'Pokémon'
`, func(func() error) error {
		t.Fatal("listing released the display")
		return nil
	})
	apps, err := client.Apps(t.Context())
	want := []App{{"--help"}, {`A Game "Remastered", 2`}, {"Pokémon"}, {"  Puzzle "}}
	if err != nil || !reflect.DeepEqual(apps, want) {
		t.Fatalf("Apps = %v, %v. Want %v", apps, err, want)
	}
}

func TestAppsErrors(t *testing.T) {
	cases := []struct {
		name   string
		stderr string
		want   error
	}{
		{"pairing", "Computer wolf.example has not been paired. Please open Moonlight to pair before retrieving games list.", ErrNotPaired},
		{"offline", "Failed to connect to wolf.example", ErrHostOffline},
		{"unknown", "secret credential", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := fakeClient(t, "printf '%s\\n' '"+tc.stderr+"' >&2\nexit 1\n", func(run func() error) error { return run() })
			_, err := client.Apps(t.Context())
			if err == nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("Apps error = %v. Want %v", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret credential") {
				t.Fatal("Apps error included process stderr")
			}
		})
	}
}

func TestPairVerifiesAfterHandoff(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"paired", nil},
		{"cancelled", ErrNotPaired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_PAIRED", tc.name)
			marker := filepath.Join(t.TempDir(), "menu-restored")
			t.Setenv("TEST_RESTORED", marker)
			client := fakeClient(t, `
case "$1" in
pair)
    [ "$QT_QPA_PLATFORM" = eglfs ] && [ "$*" = 'pair -- wolf.example' ] || exit 17
    exit 0
    ;;
list)
    [ "$QT_QPA_PLATFORM" = offscreen ] && [ -f "$TEST_RESTORED" ] || exit 18
    if [ "$TEST_PAIRED" = paired ]; then
        printf '%s\n' Steam
        exit 0
    fi
    printf '%s\n' 'Please open Moonlight to pair before retrieving games list.' >&2
    exit 1
    ;;
esac
exit 19
`, func(run func() error) error {
				return errors.Join(run(), os.WriteFile(marker, nil, 0600))
			})
			if err := client.Pair(t.Context(), WolfHost); err != nil {
				t.Fatal(err)
			}
			if _, err := client.Paired(t.Context(), WolfHost); !errors.Is(err, tc.want) {
				t.Fatalf("Paired = %v. Want %v", err, tc.want)
			}
		})
	}
}

func TestPlayHandoff(t *testing.T) {
	var events []string
	client := fakeClient(t, `
[ "$QT_QPA_PLATFORM" = eglfs ] && [ "$#" = 9 ] && [ "$9" = '--game; $literal' ] || exit 17
[ "$1 $2 $3 $4 $5 $6 $7 $8" = 'stream --1080 --fps 60 --video-codec HEVC -- wolf.example' ] || exit 18
exit 29
`, func(run func() error) error {
		events = append(events, "release")
		defer func() { events = append(events, "acquire") }()
		return run()
	})
	err := client.Play(t.Context(), App{Name: "--game; $literal"}, display.Picture{})
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 29 {
		t.Fatalf("Play = %v. Want exit status 29", err)
	}
	if !reflect.DeepEqual(events, []string{"release", "acquire"}) {
		t.Fatalf("Handoff = %v", events)
	}
}

func TestMissingMoonlightKeepsDisplay(t *testing.T) {
	client, err := New(Options{
		Host:       "wolf.example",
		Executable: filepath.Join(t.TempDir(), "uninstalled"),
		DRM:        true,
		Handoff: func(func() error) error {
			t.Fatal("missing Moonlight released the display")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Apps(t.Context()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Apps = %v. Want ErrUnavailable", err)
	}
	if err := client.Play(t.Context(), App{Name: "Steam"}, display.Picture{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Play = %v. Want ErrUnavailable", err)
	}
}

func TestPlayCancellationReacquires(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	released := make(chan struct{})
	acquired := make(chan struct{})
	client := fakeClient(t, "exec sleep 30\n", func(run func() error) error {
		close(released)
		defer close(acquired)
		return run()
	})
	done := make(chan error, 1)
	go func() { done <- client.Play(ctx, App{Name: "Steam"}, display.Picture{}) }()
	<-released
	if _, err := client.Apps(t.Context()); !errors.Is(err, ErrBusy) {
		t.Fatalf("overlapping Apps = %v. Want ErrBusy", err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Play = %v. Want context cancellation", err)
		}
	case <-time.After(stopTimeout + time.Second):
		t.Fatal("Moonlight did not stop")
	}
	select {
	case <-acquired:
	default:
		t.Fatal("Play returned before the display was restored")
	}
}
