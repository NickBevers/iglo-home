package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/NickBevers/iglo-home/internal/display/oledcare"
)

type appearance struct {
	path     string
	animated bool
	idlePath string
	idle     *oledcare.Level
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
		value := "off"
		if next {
			value = "on"
		}
		if err := writePreference(a.path, value); err != nil {
			return err
		}
	}
	a.animated = next
	return nil
}

func (a *appearance) loadIdle(path string) error {
	level := oledcare.Strong
	if path != "" {
		value, err := os.ReadFile(path)
		switch {
		case err == nil:
			level, err = oledcare.Parse(strings.TrimSuffix(string(value), "\n"))
			if err != nil {
				return err
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	a.idle, a.idlePath = &level, path
	return nil
}

func (a *appearance) adjustIdle() error {
	next := a.idle.Next()
	if a.idlePath != "" {
		if err := writePreference(a.idlePath, next.String()); err != nil {
			return err
		}
	}
	*a.idle = next
	return nil
}

func writePreference(path, value string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".appearance-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(value + "\n")
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
