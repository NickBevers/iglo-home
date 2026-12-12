// Package input describes actions shared by keyboards, controllers and remotes.
package input

type Kind string

const (
	Up        Kind = "up"
	Down      Kind = "down"
	Left      Kind = "left"
	Right     Kind = "right"
	OK        Kind = "ok"
	Back      Kind = "back"
	Home      Kind = "home"
	Menu      Kind = "menu"
	PlayPause Kind = "play-pause"
	Stop      Kind = "stop"
	Next      Kind = "next"
	Previous  Kind = "previous"
	Text      Kind = "text"
	Scroll    Kind = "scroll"
)

type Action struct {
	Kind    Kind
	Text    string
	Repeat  bool
	ScrollY int // Signed vertical wheel steps. Positive moves down.
}

// Direction maps a wheel step to vertical focus on screens without a viewport.
func (a Action) Direction() Kind {
	if a.Kind != Scroll {
		return a.Kind
	}
	if a.ScrollY < 0 {
		return Up
	}
	if a.ScrollY > 0 {
		return Down
	}
	return ""
}
