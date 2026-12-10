// Package config reads settings for one iglo-home instance.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

type Config struct {
	DRM   DRM   `json:"drm"`
	Input Input `json:"input"`
	MPV   MPV   `json:"mpv"`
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
	Binary      string `json:"binary"`
	DRMMode     string `json:"drm_mode"`
	HWDec       string `json:"hwdec"`
	AudioDevice string `json:"audio_device"`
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
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("config needs a single JSON object")
	}
	return cfg, nil
}
