// Package input describes actions shared by keyboards, controllers and remotes.
package input

import "time"

type Kind string

const (
	Up        Kind = "up"
	Down      Kind = "down"
	Left      Kind = "left"
	Right     Kind = "right"
	OK        Kind = "ok"
	Back      Kind = "back"
	Home      Kind = "home"
	HomeHeld  Kind = "home held" // follows the Home of a controller after a second
	Menu      Kind = "menu"
	PlayPause Kind = "play-pause"
	Stop      Kind = "stop"
	Next      Kind = "next"
	Previous  Kind = "previous"
	Text      Kind = "text"
)

type Source string

const (
	CEC            Source = "CEC remote"
	ControllerMode Source = "controller mode button"
	LinuxKey       Source = "Linux input key"
)

func (s Source) String() string {
	if s == "" {
		return "unknown"
	}
	return string(s)
}

type Action struct {
	Source Source
	Kind   Kind
	Text   string
	Repeat bool
	// PossibleTap marks a repeated CEC arrow that may be a new press.
	PossibleTap bool
	// VerticalSteps is a navigation hint for a held arrow. Zero moves one row.
	VerticalSteps uint8
	// At is when the key arrived. A key can wait behind a slow display, so a
	// late one must not look new. Zero means not recorded.
	At time.Time
}

// Now returns the action with the current time as its arrival.
func (a Action) Now() Action {
	a.At = time.Now()
	return a
}
