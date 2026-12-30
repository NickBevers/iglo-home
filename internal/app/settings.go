package app

import (
	"github.com/NickBevers/iglo-home/internal/ui/home"
	"github.com/NickBevers/iglo-home/internal/ui/settings"
)

func settingsPages(sections []home.Section, options Options) settings.Pages {
	groups := sections[home.Settings].Groups
	facts := func(items []home.Fact) []settings.Row {
		rows := make([]settings.Row, 0, len(items))
		for _, fact := range items {
			rows = append(rows, settings.Row{Label: fact.Label, Value: fact.Value})
		}
		return rows
	}
	display := groups[1].Facts
	pages := settings.Pages{Details: map[settings.Page][]settings.Group{
		settings.Display: {
			{Rows: []settings.Row{
				{Label: "Output", Detail: "Video output mode", Value: display[0].Value},
				{Label: "Menus drawn at", Detail: "Interface resolution", Value: display[1].Value},
			}},
			{Label: "Display details", Rows: facts(display[2:])},
		},
		settings.Remote: {{Label: "Supported input", Rows: facts(groups[2].Facts)}},
		settings.About:  {{Label: "About", Rows: facts(groups[0].Facts)}},
	}}
	if options.Phone != "" {
		pages.Details[settings.Remote] = append([]settings.Group{
			{Rows: []settings.Row{
				{Label: "Phone remote", Detail: "Open this address on a phone on the same local network.", Value: options.Phone, Accent: true},
			}},
		}, pages.Details[settings.Remote]...)
	}
	videoName, videoDetail := "Iglo Video", "Set up a video provider to browse your library."
	if options.Films.Provider != nil {
		videoName = options.Films.Provider.Name()
		videoDetail = "Films and series library"
		if options.Films.Fallback != nil {
			videoDetail = "Jellyfin fallback available"
		}
	}
	gamesDetail := "Set a Wolf host in your Iglo Home config."
	if options.Games != nil {
		gamesDetail = "Game streaming"
	}
	pages.Sections[settings.General] = []settings.Group{{Rows: []settings.Row{
		{Label: "Appearance", Detail: "Dashboard background and OLED care", Target: settings.Appearance},
		{Label: "Display", Detail: "Output mode and interface resolution", Target: settings.Display},
		{Label: "Remote", Detail: "Phone remote and supported input", Target: settings.Remote},
		{Label: "About", Detail: "Version and platform", Target: settings.About},
	}}}
	if options.SetTVBrightness != nil {
		pages.Sections[settings.General][0].Rows = append(pages.Sections[settings.General][0].Rows, settings.Row{
			Label: "TV brightness", Detail: "Adjust OLED Pixel Brightness", Target: settings.Brightness,
		})
	}
	pages.Sections[settings.Films] = []settings.Group{
		{Rows: []settings.Row{settingsService(videoName, videoDetail, options.Films.Provider != nil)}},
		{Rows: []settings.Row{{Label: "Playback defaults", Detail: "Audio and subtitles by category", Target: settings.PlaybackDefaults}}},
	}
	pages.Sections[settings.Music] = []settings.Group{
		{Rows: []settings.Row{settingsService("Iglo Music", "Music player for this TV", options.Music != nil)}},
	}
	if options.Music != nil {
		pages.Sections[settings.Music] = append(pages.Sections[settings.Music],
			settings.Group{Rows: []settings.Row{{Label: "Pair a phone", Detail: "Scan a code to connect Iglo Music", Target: settings.PairPhone}}})
	}
	pages.Sections[settings.Games] = []settings.Group{
		{Rows: []settings.Row{settingsService("Wolf and Moonlight", gamesDetail, options.Games != nil)}},
	}
	return pages
}

type gameAutosave struct {
	path    string
	enabled bool
}

func addGameAutosave(pages *settings.Pages, autosave *gameAutosave) {
	pages.Sections[settings.Games] = append(pages.Sections[settings.Games], settings.Group{Rows: []settings.Row{{
		Label: "Game autosave", Detail: "Each minute, not GameCube. Resumed games always save. Menu: hold Select, then R.",
		Target: settings.GameAutosave, Toggle: &autosave.enabled,
	}}})
}

func settingsService(label, detail string, configured bool) settings.Row {
	status := "Setup needed"
	if configured {
		status = "Configured"
	}
	return settings.Row{Label: label, Detail: detail, Value: status, Badge: true, Accent: configured}
}
