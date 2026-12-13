// Package musicalbum draws the pinned cover and credits next to an album's tracks.
package musicalbum

import (
	"image"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/musiccover"
	"github.com/NickBevers/iglo-home/internal/ui/text"
)

type Info struct {
	ArtKey  string
	Artist  string
	Summary string
}

func DrawCover(dst *image.RGBA, cover image.Image) image.Rectangle {
	box := image.Rect(theme.Left, theme.MusicBrowseTop, theme.Left+theme.MusicAlbumCoverSize, theme.MusicBrowseTop+theme.MusicAlbumCoverSize)
	musiccover.Draw(dst, box, cover)
	return box
}

func Draw(dst *image.RGBA, info Info, cover image.Image, regular, bold *text.Fonts) {
	box := DrawCover(dst, cover)
	y := box.Max.Y + theme.MusicAlbumTextGap
	for _, line := range bold.Wrap(theme.StatusSize, box.Dx(), info.Artist) {
		bold.Draw(dst, image.Pt(box.Min.X, y), theme.StatusSize, theme.MusicText, line)
		y += theme.MusicAlbumTextGap
		if y > box.Max.Y+2*theme.MusicAlbumTextGap {
			break
		}
	}
	regular.Draw(dst, image.Pt(box.Min.X, y), theme.MinText, theme.MusicMuted, info.Summary)
}
