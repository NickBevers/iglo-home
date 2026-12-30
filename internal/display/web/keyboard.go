package web

import (
	"encoding/json"
	"net/http"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/input"
)

var keys = map[string]input.Kind{
	"ArrowUp":            input.Up,
	"ArrowDown":          input.Down,
	"ArrowLeft":          input.Left,
	"ArrowRight":         input.Right,
	"Enter":              input.OK,
	"Backspace":          input.Back,
	"Escape":             input.Back,
	"Home":               input.Home,
	"ContextMenu":        input.Menu,
	"F10":                input.Menu,
	" ":                  input.PlayPause,
	"MediaPlayPause":     input.PlayPause,
	"MediaStop":          input.Stop,
	"MediaTrackNext":     input.Next,
	"MediaTrackPrevious": input.Previous,
}

func (d *Display) key(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Iglo-Request") != "1" {
		http.Error(w, "Missing request header", http.StatusForbidden)
		return
	}
	var key string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128)).Decode(&key); err != nil {
		http.Error(w, "Invalid key", http.StatusBadRequest)
		return
	}
	action := input.Action{Kind: keys[key], Repeat: r.Header.Get("X-Iglo-Key-Repeat") == "1"}
	if action.Kind == "" {
		character, size := utf8.DecodeRuneInString(key)
		if size != len(key) || !unicode.IsPrint(character) || character == utf8.RuneError {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		action = input.Action{Kind: input.Text, Text: key}
	}
	select {
	case d.actions <- action.Now():
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Input queue is full", http.StatusServiceUnavailable)
	}
}
