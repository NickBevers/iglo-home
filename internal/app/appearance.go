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
	deep     bool
}

func readAppearance(path string) (appearance, error) {
	animated, err := readToggle(path)
	return appearance{path: path, animated: animated}, err
}

func readToggle(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	value, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch string(value) {
	case "on\n":
		return true, nil
	case "off\n":
	default:
		return false, errors.New("invalid on or off setting")
	}
	return false, nil
}

func (a *appearance) toggle() error {
	return togglePreference(a.path, &a.animated)
}

func togglePreference(path string, current *bool) error {
	next := !*current
	if path != "" {
		value := "off"
		if next {
			value = "on"
		}
		if err := writePreference(path, value); err != nil {
			return err
		}
	}
	*current = next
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
	deep, err := readToggle(a.deepPath())
	a.deep = deep
	return err
}

func (a *appearance) deepPath() string {
	if a.idlePath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.idlePath), "idle-screen")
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
