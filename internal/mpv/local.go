package mpv

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// LocalRequest reads color and cadence from a regular file when ffprobe is
// available. Playback can proceed with the original options if probing fails.
func LocalRequest(ctx context.Context, source string) Request {
	request := Request{Source: source}
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return request
	}
	path, err := filepath.Abs(source)
	if err != nil {
		return request
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// Verified with Raspberry Pi OS ffprobe 7.1.5 on 2026-12-11.
	command := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file",
		"-select_streams", "V:0", "-show_entries",
		"stream=codec_name,pix_fmt,color_range,color_space,color_transfer,color_primaries,avg_frame_rate,r_frame_rate:stream_side_data=side_data_type",
		"-of", "json", "-i", path)
	output, err := command.Output()
	if err == nil {
		request.applyLocalProbe(output)
	}
	return request
}

func (r *Request) applyLocalProbe(data []byte) {
	var probe struct {
		Streams []struct {
			Codec       string `json:"codec_name"`
			PixelFormat string `json:"pix_fmt"`
			ColorRange  string `json:"color_range"`
			ColorSpace  string `json:"color_space"`
			Transfer    string `json:"color_transfer"`
			Primaries   string `json:"color_primaries"`
			AverageRate string `json:"avg_frame_rate"`
			RealRate    string `json:"r_frame_rate"`
			SideData    []struct {
				Type string `json:"side_data_type"`
			} `json:"side_data_list"`
		}
	}
	if json.Unmarshal(data, &probe) != nil || len(probe.Streams) != 1 {
		return
	}
	stream := probe.Streams[0]
	r.FrameRate = parseFrameRate(stream.AverageRate)
	if r.FrameRate == 0 {
		r.FrameRate = parseFrameRate(stream.RealRate)
	}
	r.HDR = stream.Transfer == "smpte2084" || stream.Transfer == "arib-std-b67"
	for _, data := range stream.SideData {
		if data.Type == "DOVI configuration record" {
			r.HDR = true
			return
		}
	}
	scanout := stream.Codec == "hevc" && stream.PixelFormat == "yuv420p10le" &&
		stream.Primaries == "bt2020" && stream.ColorSpace == "bt2020nc" && stream.ColorRange == "tv"
	r.HDR10Scanout = scanout && stream.Transfer == "smpte2084"
	r.HLGScanout = scanout && stream.Transfer == "arib-std-b67"
}

func parseFrameRate(rate string) float64 {
	num, den, ok := strings.Cut(rate, "/")
	n, errNum := strconv.ParseUint(num, 10, 32)
	d, errDen := strconv.ParseUint(den, 10, 32)
	if !ok || errNum != nil || errDen != nil || d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}
