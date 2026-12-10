package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/NickBevers/iglo-home/internal/ui/home"
)

const appearanceLabel = "Appearance"

type appearance struct {
	path     string
	animated bool
}

func readAppearance(path string) (appearance, error) {
	settings := appearance{path: path}
	if path == "" {
		return settings, nil
	}
	value, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	switch string(value) {
	case "on\n":
		settings.animated = true
	case "off\n":
	default:
		return settings, errors.New("invalid animated background setting")
	}
	return settings, nil
}

func (a *appearance) toggle() error {
	next := !a.animated
	if a.path != "" {
		if err := writeAppearance(a.path, next); err != nil {
			return err
		}
	}
	a.animated = next
	return nil
}

func (a appearance) group() home.Group {
	value := "Off"
	if a.animated {
		value = "On"
	}
	return home.Group{Label: appearanceLabel, Facts: []home.Fact{
		{Label: "Animated background", Value: value},
		{Label: "Change setting", Value: "Press OK"},
	}}
}

func writeAppearance(path string, enabled bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".appearance-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	value := "off\n"
	if enabled {
		value = "on\n"
	}
	_, err = file.WriteString(value)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
