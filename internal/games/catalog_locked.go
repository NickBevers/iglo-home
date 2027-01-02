package games

import (
	"context"
	"fmt"
	"io"
)

// Locked is the catalog of a TV without a token. It never contacts the service.
type Locked struct{}

var errLocked = fmt.Errorf("%w: %w", ErrTVToken, ErrNoToken)

func (Locked) Systems(context.Context) ([]System, error) { return nil, errLocked }
func (Locked) Games(context.Context, string, string, string) (Page, error) {
	return Page{}, errLocked
}
func (Locked) Cover(context.Context, string) (io.ReadCloser, error) { return nil, errLocked }
func (Locked) Prepare(context.Context, string, string, LaunchOptions) (Launch, error) {
	return Launch{}, errLocked
}
func (Locked) Cancel(context.Context, string) error { return errLocked }
func (Locked) Checkpoints(context.Context, string, Save) ([]Checkpoint, error) {
	return nil, errLocked
}
func (Locked) Events(context.Context, string) (EventList, error) { return EventList{}, errLocked }
func (Locked) PreviewEvent(context.Context, string, string) (EventPreview, error) {
	return EventPreview{}, errLocked
}
func (Locked) ApplyEvent(context.Context, string, string, string) (string, error) {
	return "", errLocked
}
func (Locked) SaveBackups(context.Context, string) ([]SaveBackup, error) { return nil, errLocked }
func (Locked) RestoreBackup(context.Context, string, string) error       { return errLocked }
