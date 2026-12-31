package gamepage

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"unicode"

	"github.com/NickBevers/iglo-home/internal/theme"
	"github.com/NickBevers/iglo-home/internal/ui/gamescene"
	"github.com/NickBevers/iglo-home/internal/ui/hero"
	"github.com/NickBevers/iglo-home/internal/ui/paint"
)

// Wolf gives only names. An app that is not here shows its first letter.
var appIcons = map[string]gamescene.Icon{
	"steam": gamescene.PadIcon, "retroarch": gamescene.PadIcon, "lutris": gamescene.PadIcon, "heroic": gamescene.PadIcon,
	"emulationstation": gamescene.PadIcon, "pegasus": gamescene.PadIcon, "dolphin": gamescene.PadIcon, "scummvm": gamescene.PadIcon,
	"desktop": gamescene.DeskIcon, "firefox": gamescene.GlobeIcon, "kodi": gamescene.FilmIcon, "vlc": gamescene.FilmIcon,
	"prism launcher": gamescene.BrickIcon,
}

// appInk stays the same for a name.
func appInk(name string) color.RGBA {
	sum := 7
	for _, letter := range name {
		sum = (sum*31 + int(letter)) % 9973
	}
	return color.RGBA(theme.GameAppInks[sum%len(theme.GameAppInks)])
}

const ringReach = theme.GameRing + theme.GameRingGap

func (v *View) lines() int {
	return (len(v.Items) + theme.GameTilesShown - 1) / theme.GameTilesShown
}

// app is the tile of one of them.
func (v *View) app(index int) image.Rectangle {
	top := theme.GameTileTop
	if v.lines() > 1 {
		top = theme.GameGridTop + (index/theme.GameTilesShown-v.First)*theme.GameGridPitch
	}
	at := image.Pt(theme.Left+index%theme.GameTilesShown*theme.GameTilePitch, top)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(theme.GameTileSize, theme.GameTileSize))}
}

// tiles is the part of the screen that has all of them.
func (v *View) tiles() image.Rectangle {
	top, end := theme.GameTileTop, theme.GameTileTop+theme.GameTileSize
	if v.lines() > 1 {
		top, end = theme.GameGridTop, theme.GameGridBottom
	}
	return image.Rect(theme.Left, top, theme.Right, end).Inset(-ringReach)
}

func scrollbar() image.Rectangle {
	return image.Rect(theme.GameScrollLeft, theme.GameGridTop, theme.GameScrollLeft+theme.GameScrollWidth, theme.GameGridBottom)
}

// appHead has all text above the tiles.
func (v *View) appHead() image.Rectangle {
	top := theme.EventMetaY - theme.MinText
	return image.Rect(theme.Left-theme.GameTilePad, top, theme.Left+theme.EventTextWidth, v.tiles().Min.Y)
}

func (v *View) action() string {
	if v.Apps && v.Problem != nil {
		return "Try again"
	}
	return v.Items[v.selected()].Action
}

func (s *Screen) drawAppsHead(dst *image.RGBA, view *View) {
	count, grid := len(view.Items), view.lines() > 1
	meta := "Wolf app"
	if count > 1 {
		meta = fmt.Sprintf("Wolf app %d of %d", view.selected()+1, count)
	}
	s.hero.Meta(dst, image.Pt(theme.Left, theme.EventMetaY), view.accent(), meta)
	head, text, ink := "", "", theme.Text
	if view.Starting != NotStarting {
		head, text = startWords[Handover].name, "Moonlight opens the app."
		if view.Starting == Closing {
			head, text = startWords[Closing].name, startWords[Closing].detail+"."
		}
	} else if view.Problem != nil {
		head, text, ink = view.Problem.Headline, view.Problem.Text, theme.Pending
	}
	sizes, limit := theme.EventTitleSizes, 2
	if grid {
		if sizes, limit = theme.GameAppTitles, 3; head != "" {
			sizes, limit = theme.GameAppTitle, 1
		}
	}
	size, lead, lines := s.hero.Title(view.Items[view.selected()].Name, sizes, limit)
	y := theme.EventMetaY + theme.EventTitleLead + size
	for i, line := range lines {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y+i*lead), size, theme.Text, line)
	}
	y += (len(lines) - 1) * lead
	button := y + theme.GameAppButton
	if head != "" {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, y+theme.GameAppSay), theme.GameProblemSize, ink, hero.Fit(s.hero.Bold, theme.GameProblemSize, theme.EventTextWidth, head))
		s.hero.Regular.Draw(dst, image.Pt(theme.Left, y+theme.GameAppSayMore), theme.GameProblemTextSize, theme.EventNote,
			hero.Fit(s.hero.Regular, theme.GameProblemTextSize, theme.EventTextWidth, text))
		button = y + theme.GameAppButtonLow
	}
	if grid || view.Starting != NotStarting {
		return
	}
	icon := gamescene.ArrowIcon
	if view.Problem != nil {
		icon = gamescene.RefreshIcon
	}
	s.drawAction(dst, view, button, view.action(), icon)
	if count > 1 {
		s.hero.Bold.Draw(dst, image.Pt(theme.Left, theme.GameRecentShelfY), theme.BrowserLabelSize, theme.Text, view.Title)
	}
}

// drawAction is the large button of a page.
func (s *Screen) drawAction(dst *image.RGBA, view *View, top int, label string, icon gamescene.Icon) image.Rectangle {
	area, middle, ink := s.hero.Button(dst, image.Pt(theme.Left, top), view.accent(), view.focused(), label)
	s.stencil.Draw(dst, area, icon, middle, theme.EventActionIcon, 0, ink, ink)
	return area
}

func (s *Screen) drawApps(dst *image.RGBA, view *View) {
	first, end := view.Shown()
	for i := first; i < min(end, len(view.Items)); i++ {
		if view.Starting == NotStarting || i == view.selected() {
			s.drawApp(dst, view, i)
		}
	}
	if more := view.lines() - theme.GameGridRows; more > 0 && view.Starting == NotStarting {
		track := scrollbar()
		paint.Rounded(dst, track, theme.GameScrollWidth/2, theme.EventCardEdge)
		track.Min.Y += (track.Dy() - theme.GameScrollThumb) * view.First / more
		track.Max.Y = track.Min.Y + theme.GameScrollThumb
		paint.Rounded(dst, track, theme.GameScrollWidth/2, view.accent())
	}
}

func (s *Screen) drawApp(dst *image.RGBA, view *View, index int) {
	area, name := view.app(index), view.Items[index].Name
	own, chosen := appInk(name), index == view.selected()
	if chosen && view.Starting == NotStarting {
		edge, ring := theme.EventMuted, theme.GameRingRest
		if view.focused() {
			edge, ring = view.accent(), theme.GameRing
		}
		paint.Outlined(dst, area.Inset(-theme.GameRingGap-ring), theme.GameTileRadius+theme.GameRingGap+ring, ring, edge, theme.EventInk)
	}
	top, bottom, ink, letters := blend(theme.EventCard, own, theme.GameAppTop), blend(theme.EventCard, own, theme.GameAppBottom), own, theme.Text
	if !chosen {
		dark := color.RGBA{A: 255}
		top, bottom, ink = blend(dark, top, theme.GameAppDim), blend(dark, bottom, theme.GameAppDim), blend(top, own, theme.GameAppDim)
		letters = theme.Secondary
	}
	paint.Shaded(dst, area, theme.GameTileRadius, top, bottom)
	room := theme.GameTileSize - 2*theme.GameAppPad
	lines := hero.Wrap(s.hero.Bold, theme.MinText, room, theme.GameAppLines, s.spaced(name, room))
	size := theme.GameAppIcon
	if len(lines) == theme.GameAppLines {
		size = theme.GameAppIconSmall
	}
	at := area.Min.Add(image.Pt(theme.GameAppPad, theme.GameAppPad))
	if icon, known := appIcons[strings.ToLower(name)]; known {
		s.stencil.Draw(dst, area, icon, at.Add(image.Pt(size/2, size/2)), float64(size), gamescene.Tilt/2, ink, theme.GameIconMark)
	} else if name != "" {
		first := string([]rune(name)[:1])
		s.hero.Bold.Draw(dst, image.Pt(at.X, s.hero.Bold.CenteredBaseline(size, at.Y+size/2, "M")), size+theme.GameAppLetter, ink, first)
	}
	for i, line := range lines {
		y := area.Max.Y - theme.GameAppFoot - (len(lines)-1-i)*theme.GameAppLine
		s.hero.Bold.Draw(dst, image.Pt(area.Min.X+theme.GameAppPad, y), theme.MinText, letters, line)
	}
}

// spaced breaks a long word where a capital says that a new one begins.
func (s *Screen) spaced(name string, room int) string {
	words := strings.Fields(name)
	for i, word := range words {
		if s.hero.Bold.Reach(theme.MinText, word) <= room {
			continue
		}
		var parts strings.Builder
		last := ' '
		for _, letter := range word {
			if unicode.IsLower(last) && unicode.IsUpper(letter) {
				parts.WriteByte(' ')
			}
			parts.WriteRune(letter)
			last = letter
		}
		words[i] = parts.String()
	}
	return strings.Join(words, " ")
}

func (s *Screen) changeApps(dst *image.RGBA, before, after *View) []image.Rectangle {
	head := after.appHead()
	s.stage.Paint(dst, head)
	s.drawAppsHead(dst, after)
	s.damage = append(s.damage, head)
	if before.First != after.First {
		area := after.tiles().Union(scrollbar())
		s.stage.Paint(dst, area)
		s.drawApps(dst, after)
		s.damage = append(s.damage, area)
	} else {
		for _, index := range []int{before.Focus, after.Focus} {
			area := after.app(index).Inset(-ringReach)
			s.stage.Paint(dst, area)
			s.drawApp(dst, after, index)
			if s.damage = append(s.damage, area); before.Focus == after.Focus {
				break
			}
		}
	}
	return append(s.damage, s.drawHints(dst, after))
}
