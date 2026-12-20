package mpv

import (
	"slices"
	"testing"
)

func TestMusicBackdropLoopsWithoutTakingAudio(t *testing.T) {
	player := &Player{DRM: true, SDRVideoOverlay: true}
	args := player.musicBackdropArguments("/tmp/iglo-test-ipc")
	for _, option := range []string{"--loop-file=inf", "--aid=no", "--sid=no", "--osc=no", "--gpu-hwdec-interop=drmprime-overlay"} {
		if !slices.Contains(args, option) {
			t.Errorf("missing backdrop option %s", option)
		}
	}
}
