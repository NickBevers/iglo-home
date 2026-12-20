package app

import (
	"context"
	"os"
	"strconv"
	"strings"
)

type tvBrightness struct {
	set   func(context.Context, int) error
	path  string
	level int
}

func readTVBrightness(options Options) *tvBrightness {
	if options.SetTVBrightness == nil {
		return nil
	}
	b := &tvBrightness{set: options.SetTVBrightness, path: options.TVBrightnessPath, level: 50}
	data, err := os.ReadFile(b.path)
	if err == nil {
		if level, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && level >= 0 && level <= 100 {
			b.level = level
		}
	}
	return b
}

func (b *tvBrightness) apply(ctx context.Context, level int) string {
	if err := b.set(ctx, level); err != nil {
		return "Could not change TV brightness."
	}
	if level != b.level {
		b.level = level
		if b.path != "" {
			if err := writePreference(b.path, strconv.Itoa(level)); err != nil {
				return "Brightness changed. Could not remember the level."
			}
		}
	}
	return ""
}
