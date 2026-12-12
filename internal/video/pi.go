package video

import (
	"slices"
	"strings"
)

const (
	Pi4DirectContainers  = "mkv,mp4,m4v,mov,mpegts,ts"
	Pi4H264              = "h264"
	Pi4DirectVideoCodecs = Pi4H264 + ",hevc"
	Pi4H264MaxBitDepth   = 8
	Pi4H264MaxWidth      = 1920
	Pi4H264MaxHeight     = 1088
)

// Pi4Media holds the source properties needed for the direct play check.
// Empty strings and zero numbers mean the probe did not provide a value.
type Pi4Media struct {
	Container string
	Codec     string
	Profile   string
	BitDepth  int
	Width     int
	Height    int
}

func (m Pi4Media) DirectPlayable() bool {
	container := strings.ToLower(m.Container)
	if container == "matroska" {
		container = "mkv"
	}
	if container != "" && !slices.Contains(strings.Split(Pi4DirectContainers, ","), container) {
		return false
	}
	codec := strings.ToLower(m.Codec)
	if codec != "" && !slices.Contains(strings.Split(Pi4DirectVideoCodecs, ","), codec) {
		return false
	}
	return m.WithinHardLimits()
}

// WithinHardLimits leaves unfamiliar formats to mpv when there is no fallback.
func (m Pi4Media) WithinHardLimits() bool {
	if !strings.EqualFold(m.Codec, Pi4H264) {
		return true
	}
	// FFprobe can identify High 10 even when it has no separate bit depth.
	profile := strings.ToLower(m.Profile)
	return profile != "high 10" && profile != "high 10 intra" &&
		m.BitDepth <= Pi4H264MaxBitDepth && m.Width <= Pi4H264MaxWidth && m.Height <= Pi4H264MaxHeight
}
