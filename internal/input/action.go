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
)

type Action struct {
	Kind   Kind
	Text   string
	Repeat bool
	// PossibleTap marks a repeated CEC arrow that may be a new press.
	PossibleTap bool
	// VerticalSteps is a navigation hint for a held arrow. Zero moves one row.
	VerticalSteps uint8
}
