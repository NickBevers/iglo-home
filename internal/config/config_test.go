package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOptionalJellyfin(t *testing.T) {
	for _, tt := range []struct {
		name       string
		settings   string
		invalid    bool
		configured bool
		wantErr    bool
	}{
		{"valid fallback", `{"video_provider":"iglo-video","jellyfin":{"discover":true}}`, false, true, false},
		{"wrong fallback type", `{"jellyfin":{"url":42,"discover":true},"video_provider":"iglo-video"}`, true, false, false},
		{"stale fallback field", `{"video_provider":"iglo-video","jellyfin":{"old_option":true}}`, true, false, false},
		{"malformed primary provider", `{"video_provider":"jellyfin","jellyfin":{"url":42}}`, false, false, true},
		{"unknown root field", `{"video_provider":"iglo-video","unknown":true}`, false, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.settings), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if (err != nil) != tt.wantErr || cfg.InvalidJellyfin != tt.invalid || cfg.Jellyfin.Configured() != tt.configured {
				t.Fatalf("invalid = %t, configured = %t, error = %v", cfg.InvalidJellyfin, cfg.Jellyfin.Configured(), err)
			}
		})
	}
}

func TestJellyfinConfigured(t *testing.T) {
	for _, tt := range []struct {
		settings Jellyfin
		want     bool
	}{
		{Jellyfin{}, false},
		{Jellyfin{AudioLanguage: "eng"}, false},
		{Jellyfin{URL: "http://192.0.2.1:8096"}, true},
		{Jellyfin{Discover: true}, true},
	} {
		if got := tt.settings.Configured(); got != tt.want {
			t.Errorf("configured = %v, want %v", got, tt.want)
		}
	}
}
