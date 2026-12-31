package display_test

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
)

type steps struct {
	did    []string
	refuse error
}

func (s *steps) add(step string) error { s.did = append(s.did, step); return nil }

func (s *steps) Present(*image.RGBA, ...image.Rectangle) error { return s.add("present") }
func (s *steps) Release() error                                { return s.add("release") }
func (s *steps) Acquire() error                                { return s.add("acquire") }
func (s *steps) ReleaseWithFrame(*image.RGBA) error {
	return errors.Join(s.add("give away"), s.refuse)
}
func (s *steps) UpdateReleasedFrame(*image.RGBA)               {}
func (s *steps) PresentHidden(*image.RGBA, ...image.Rectangle) { s.add("hidden") }

// The page to come back to is drawn before the screen is given away, goes only
// to the hidden buffer, and gets the time at the end.
func TestPictureIsReadyBeforeTheScreenReturns(t *testing.T) {
	failed := errors.New("failed")
	for name, tc := range map[string]struct {
		refuse, run error
		want        []string
	}{
		"played":  {want: []string{"back", "give away", "hidden", "run", "back again", "hidden", "acquire"}},
		"failed":  {run: failed, want: []string{"back", "give away", "hidden", "run", "back again", "hidden", "acquire"}},
		"refused": {refuse: failed, want: []string{"back", "give away"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := &steps{refuse: tc.refuse}
			err := display.WithPicture(s, display.Picture{Frame: image.NewRGBA(display.Bounds()), Back: func(again bool) []image.Rectangle {
				if again {
					s.add("back again")
				} else {
					s.add("back")
				}
				return nil
			}}, func() error { s.add("run"); return tc.run })
			if (err != nil) != (tc.refuse != nil || tc.run != nil) || !slices.Equal(s.did, tc.want) {
				t.Errorf("%v, %q", err, s.did)
			}
		})
	}
}
