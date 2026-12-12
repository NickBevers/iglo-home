package video

import "testing"

func TestPi4PlaybackLimits(t *testing.T) {
	for _, tt := range []struct {
		name   string
		media  Pi4Media
		hard   bool
		direct bool
	}{
		{"Matroska alias", Pi4Media{Container: "matroska", Codec: "h264"}, true, true},
		{"High 10 without bit depth", Pi4Media{Codec: "h264", Profile: "High 10"}, false, false},
		{"1920 by 1088", Pi4Media{Codec: "h264", Width: 1920, Height: 1088}, true, true},
		{"1920 by 1090", Pi4Media{Codec: "h264", Width: 1920, Height: 1090}, false, false},
		{"too wide", Pi4Media{Codec: "h264", Width: 1921}, false, false},
		{"10 bit H.264", Pi4Media{Codec: "h264", BitDepth: 10}, false, false},
		{"unknown fields", Pi4Media{}, true, true},
		{"10 bit HEVC", Pi4Media{Codec: "hevc", Profile: "Main 10", BitDepth: 10, Width: 3840, Height: 2160}, true, true},
		{"WebM", Pi4Media{Container: "webm", Codec: "h264"}, true, false},
		{"AVI", Pi4Media{Container: "avi"}, true, false},
		{"AV1", Pi4Media{Codec: "av1"}, true, false},
		{"VP8", Pi4Media{Codec: "vp8"}, true, false},
		{"VP9", Pi4Media{Codec: "vp9"}, true, false},
		{"MPEG-2", Pi4Media{Codec: "mpeg2video"}, true, false},
		{"MPEG-4", Pi4Media{Codec: "mpeg4"}, true, false},
		{"VC-1", Pi4Media{Codec: "vc1"}, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if hard, direct := tt.media.WithinHardLimits(), tt.media.DirectPlayable(); hard != tt.hard || direct != tt.direct {
				t.Errorf("hard limits = %t, full profile = %t, want %t and %t", hard, direct, tt.hard, tt.direct)
			}
		})
	}
}
