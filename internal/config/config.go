// Package config reads settings for one iglo-home instance.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type Config struct {
	Phone    Phone    `json:"phone"`
	Games    Games    `json:"games"`
	Music    Music    `json:"music"`
	StateDir string   `json:"state_dir"`
	Jellyfin Jellyfin `json:"jellyfin"`
	// InvalidJellyfin records a malformed fallback block in Iglo Video mode.
	InvalidJellyfin bool `json:"-"`
	// VideoProvider picks the service behind Films and series: "jellyfin"
	// (the default) or "iglo-video".
	VideoProvider string       `json:"video_provider"`
	IgloVideo     IgloVideo    `json:"iglo_video"`
	DRM           DRM          `json:"drm"`
	Input         Input        `json:"input"`
	MPV           MPV          `json:"mpv"`
	TVBrightness  TVBrightness `json:"tv_brightness"`
}

type TVBrightness struct {
	IP      string `json:"ip"`
	KeyFile string `json:"key_file"`
}

type Phone struct {
	Listen        string `json:"listen"`
	AccessKeyFile string `json:"access_key_file"`
}

type Games struct {
	URL        string `json:"url"`
	TokenFile  string `json:"token_file"`
	CAFile     string `json:"ca_file"`
	Host       string `json:"host"`
	DirectHost string `json:"direct_host"`
	Moonlight  string `json:"moonlight"`
}

type Music struct {
	URL           string `json:"url"`
	TokenFile     string `json:"token_file"`
	CAFile        string `json:"ca_file"`
	BackdropVideo string `json:"backdrop_video"`
}

type DRM struct {
	Device    string `json:"device"`
	Connector string `json:"connector"`
}

type Input struct {
	EvdevPaths   []string `json:"evdev_paths"`
	CECDevice    string   `json:"cec_device"`
	DisableEvdev bool     `json:"disable_evdev"`
	DisableCEC   bool     `json:"disable_cec"`
}

type MPV struct {
	HDRRenderSize       string `json:"hdr_render_size"`
	DisableHDR10Scanout bool   `json:"disable_hdr10_scanout"`
	SDRVideoOverlay     bool   `json:"sdr_video_overlay"`
	Binary              string `json:"binary"`
	DRMMode             string `json:"drm_mode"`
	HWDec               string `json:"hwdec"`
	AudioDevice         string `json:"audio_device"`
	DRMFormat           string `json:"drm_format"`
	AudioSPDIF          string `json:"audio_spdif"`
	AudioStreamSilence  bool   `json:"audio_stream_silence"`
}

type LanguagePreference struct {
	Audio     string `json:"audio"`
	Subtitles string `json:"subtitles"`
}

type Jellyfin struct {
	Discover         bool                          `json:"discover"`
	Libraries        map[string]LanguagePreference `json:"libraries"`
	URL              string                        `json:"url"`
	AudioLanguage    string                        `json:"audio_language"`
	SubtitleLanguage string                        `json:"subtitle_language"`
}

func (j Jellyfin) Configured() bool {
	return j.URL != "" || j.Discover
}

// IgloVideo configures the Iglo Video service of Iglo-OS.
type IgloVideo struct {
	Address          string                        `json:"address"`
	ServerName       string                        `json:"server_name"`
	RootCAFile       string                        `json:"root_ca_file"`
	RootSHA256       string                        `json:"root_sha256"`
	DeviceLabel      string                        `json:"device_label"`
	Libraries        map[string]LanguagePreference `json:"libraries"`
	AudioLanguage    string                        `json:"audio_language"`
	SubtitleLanguage string                        `json:"subtitle_language"`
}

// Load returns the defaults when path is empty.
func Load(path string) (Config, error) {
	var cfg Config
	if path == "" {
		return cfg, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	input := struct {
		*Config
		Jellyfin json.RawMessage `json:"jellyfin"`
	}{Config: &cfg}
	if err := decoder.Decode(&input); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("config needs a single JSON object")
	}
	switch cfg.VideoProvider {
	case "", "jellyfin", "iglo-video":
	default:
		return Config{}, errors.New(`video_provider must be "jellyfin" or "iglo-video"`)
	}
	if len(input.Jellyfin) != 0 {
		settings := json.NewDecoder(bytes.NewReader(input.Jellyfin))
		settings.DisallowUnknownFields()
		if err := settings.Decode(&cfg.Jellyfin); err != nil {
			if cfg.VideoProvider != "iglo-video" {
				return Config{}, fmt.Errorf("read jellyfin config: %w", err)
			}
			cfg.Jellyfin = Jellyfin{}
			cfg.InvalidJellyfin = true
		}
	}
	return cfg, nil
}

// ReadSecret reads a private, single line credential.
func ReadSecret(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("could not open credential file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 4096 {
		return "", errors.New("credential file must be a regular file with mode 0600 and at most 4096 bytes")
	}
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	if err != nil || len(data) > 4096 {
		return "", errors.New("could not read credential file")
	}
	value := strings.TrimSpace(string(data))
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", errors.New("credential file must contain one nonempty line")
	}
	return value, nil
}
