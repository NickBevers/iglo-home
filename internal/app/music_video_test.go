package app

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/NickBevers/iglo-music/api"

	"github.com/NickBevers/iglo-home/internal/input"
	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/ui/musicplayer/videocontrols"
)

func TestMusicVideoShowsControlsOnInputAndDismissesThem(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 7*time.Second)
	defer cancel()
	actions := make(chan input.Action, 4)
	drawn := make(chan mpv.MusicBackdropState, 4)
	commands := make(chan input.Kind, 4)
	video := musicVideo{
		play: func(ctx context.Context, _ *image.RGBA, updates <-chan mpv.MusicBackdropState) error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case update := <-updates:
					drawn <- update
				}
			}
		},
		state: func(context.Context) (api.PlayerState, error) {
			return api.PlayerState{Track: &api.Track{}, State: api.Playing}, nil
		},
		control: func(_ context.Context, command input.Kind) error {
			commands <- command
			return nil
		},
	}
	done := make(chan error, 1)
	go func() {
		_, err := video.run(ctx, nil, actions, true)
		done <- err
	}()
	expect := func(want string) {
		t.Helper()
		select {
		case got := <-drawn:
			if !got.Playing || got.Overlay != want {
				t.Fatal("unexpected transport overlay")
			}
		case <-ctx.Done():
			t.Fatal("no transport update")
		}
	}
	expect("")
	actions <- input.Action{Kind: input.OK}
	expect(videocontrols.Draw(videocontrols.Toggle, true))
	select {
	case got := <-commands:
		t.Fatalf("opening hidden controls sent music command %v", got)
	default:
	}
	actions <- input.Action{Kind: input.Right}
	expect(videocontrols.Draw(videocontrols.Next, true))
	actions <- input.Action{Kind: input.OK}
	expect(videocontrols.Draw(videocontrols.Next, true))
	select {
	case got := <-commands:
		if got != input.Next {
			t.Fatalf("music command = %v, want Next", got)
		}
	case <-ctx.Done():
		t.Fatal("no music command")
	}
	expect("")
	actions <- input.Action{Kind: input.PlayPause}
	expect(videocontrols.Draw(videocontrols.Toggle, true))
	select {
	case got := <-commands:
		t.Fatalf("waking hidden controls sent music command %v", got)
	default:
	}
	actions <- input.Action{Kind: input.Right}
	expect(videocontrols.Draw(videocontrols.Next, true))
	actions <- input.Action{Kind: input.Right}
	expect(videocontrols.Draw(videocontrols.VideoOff, true))
	actions <- input.Action{Kind: input.OK}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("backdrop did not exit")
	}
}
