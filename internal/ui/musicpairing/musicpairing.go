// Package musicpairing draws the TV's one time phone pairing code.
package musicpairing

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
	"github.com/NickBevers/iglo-home/internal/ui/text"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

type State struct {
	Address, Fingerprint string
	ExpiresAt            time.Time
	Paired               bool
	qr                   *gozxing.BitMatrix
}

func Encode(uri, address, fingerprint string, expiresAt time.Time) (State, error) {
	matrix, err := qrcode.NewQRCodeWriter().Encode(uri, gozxing.BarcodeFormat_QR_CODE,
		0, 0, map[gozxing.EncodeHintType]interface{}{
			gozxing.EncodeHintType_ERROR_CORRECTION: "M",
			gozxing.EncodeHintType_MARGIN:           theme.MusicPairQuietModules,
		})
	if err != nil || matrix.GetWidth() > theme.MusicPairQRSize {
		return State{}, errors.New("Could not draw the pairing code.")
	}
	return State{Address: address, Fingerprint: fingerprint, ExpiresAt: expiresAt, qr: matrix}, nil
}

func (s State) Remaining(now time.Time) int {
	return int(max(0, s.ExpiresAt.Sub(now)+time.Second-1) / time.Second)
}

type Screen struct {
	regular, bold *text.Fonts
}

func New() (*Screen, error) {
	regular, err := text.New()
	if err != nil {
		return nil, err
	}
	bold, err := text.NewBold()
	if err != nil {
		return nil, err
	}
	return &Screen{regular: regular, bold: bold}, nil
}

func (s *Screen) Draw(dst *image.RGBA, state State, message string, loading bool, remaining int) image.Rectangle {
	paint.Fill(dst, dst.Bounds(), theme.MusicBackground)
	s.bold.Draw(dst, image.Pt(theme.Left, theme.HeaderBaseline), theme.HeaderSize, theme.MusicText, "Pair a phone")
	switch {
	case loading:
		s.center(dst, s.regular, theme.Height/2, theme.StatusSize, "Getting a pairing code…")
	case state.Paired:
		s.center(dst, s.bold, theme.Height/2, theme.HeaderSize, "Phone paired")
	case message != "":
		box := centeredBox(theme.MusicPairMessageWidth, theme.Height/2, theme.MusicPairStatusHeight)
		for index, line := range s.regular.Wrap(theme.StatusSize, box.Dx(), message) {
			s.center(dst, s.regular, box.Min.Y+index*theme.MusicPairStatusHeight, theme.StatusSize, line)
		}
	case remaining > 0 && state.qr != nil:
		s.center(dst, s.regular, theme.MusicPairInstructionY, theme.StatusSize, "Scan with Iglo Music on your phone")
		drawQR(dst, state.qr)
		s.center(dst, s.bold, theme.MusicPairAddressY, theme.StatusSize, state.Address)
		s.center(dst, s.regular, theme.MusicPairFingerprintY, theme.MinText, state.Fingerprint)
		prefix := "Expires in"
		x := theme.Width/2 - s.regular.Width(theme.StatusSize, prefix)
		s.regular.Draw(dst, image.Pt(x, s.regular.CenteredBaseline(theme.StatusSize, theme.MusicPairStatusY, prefix)), theme.StatusSize, theme.MusicText, prefix)
		s.DrawCountdown(dst, remaining)
	default:
		s.center(dst, s.bold, theme.Height/2, theme.HeaderSize, "Code expired")
	}
	if !loading {
		button := centeredBox(theme.MusicPairActionWidth, theme.MusicPairActionTop, theme.MusicPairActionHeight)
		paint.Outlined(dst, button, theme.RowRadius, theme.FocusRing, theme.Focus, theme.MusicRaised)
		label := "Get a new code"
		if state.Paired {
			label = "Done"
		}
		s.center(dst, s.bold, button.Min.Y+button.Dy()/2, theme.MinText, label)
	}
	return dst.Bounds()
}

func (s *Screen) DrawCountdown(dst *image.RGBA, remaining int) image.Rectangle {
	x := theme.Width/2 + theme.MusicPairStatusGap
	y := theme.MusicPairStatusY - theme.MusicPairStatusHeight/2
	area := image.Rect(x, y, x+theme.MusicPairStatusWidth, y+theme.MusicPairStatusHeight)
	paint.Fill(dst, area, theme.MusicBackground)
	value := fmt.Sprintf("%d:%02d", remaining/60, remaining%60)
	s.regular.Draw(dst, image.Pt(x, s.regular.CenteredBaseline(theme.StatusSize, theme.MusicPairStatusY, value)), theme.StatusSize, theme.MusicText, value)
	return area
}

func (s *Screen) center(dst *image.RGBA, fonts *text.Fonts, y, size int, label string) {
	x := (theme.Width - fonts.Width(size, label)) / 2
	fonts.Draw(dst, image.Pt(x, fonts.CenteredBaseline(size, y, label)), size, theme.MusicText, label)
}

func centeredBox(width, y, height int) image.Rectangle {
	left := (theme.Width - width) / 2
	return image.Rect(left, y, left+width, y+height)
}

func drawQR(dst *image.RGBA, matrix *gozxing.BitMatrix) {
	modules := matrix.GetWidth()
	scale := theme.MusicPairQRSize / modules
	size := scale * modules
	box := centeredBox(size, theme.MusicPairQRTop+(theme.MusicPairQRSize-size)/2, size)
	paint.Fill(dst, box, theme.MusicPairQRLight)
	for y := range modules {
		for x := range modules {
			if matrix.Get(x, y) {
				left, top := box.Min.X+x*scale, box.Min.Y+y*scale
				paint.Fill(dst, image.Rect(left, top, left+scale, top+scale), theme.MusicPairQRDark)
			}
		}
	}
}
