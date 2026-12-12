package iglovideo

import (
	"context"
	"errors"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

// Provider puts the client behind the screens' video.Provider. Pairing
// takes the place of Jellyfin Quick Connect.
type Provider struct {
	Client           *Client
	JellyfinFallback bool
}

func (p *Provider) Name() string { return "Iglo Video" }

func (p *Provider) Catalog(context.Context) (video.Catalog, error) {
	ok, err := p.Client.Resume()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, video.ErrSignedOut
	}
	return catalog{client: p.Client, jellyfinFallback: p.JellyfinFallback}, nil
}

func (p *Provider) BeginSignIn(ctx context.Context) (video.SignIn, error) {
	pairing, err := p.Client.StartPairing(ctx)
	if err != nil {
		return video.SignIn{}, err
	}
	return video.SignIn{
		Code: pairing.Code, PollAfter: pairing.PollAfter, Expires: pairing.Expires, Secret: pairing,
		Title:        "Pair with Iglo Video",
		CodeLabel:    "PAIRING CODE",
		Address:      "https://" + p.Client.opts.Address,
		Instructions: "Open Iglo-OS and go to Apps, then Video. Select Household and approve the code shown here.",
		Waiting:      "Approve this code in Iglo-OS under Apps, Video, then try again.",
	}, nil
}

func (p *Provider) FinishSignIn(ctx context.Context, signIn video.SignIn) (bool, error) {
	pairing, ok := signIn.Secret.(Pairing)
	if !ok {
		return false, video.ErrSignedOut
	}
	approved, err := p.Client.PollPairing(ctx, pairing)
	if err != nil || !approved {
		return false, err
	}
	_, err = p.Client.ExchangePairing(ctx, pairing)
	return err == nil, err
}

type catalog struct {
	client           *Client
	jellyfinFallback bool
}

func (c catalog) Libraries(ctx context.Context) ([]video.Library, error) {
	if _, err := c.client.Libraries(ctx); err != nil {
		return nil, err
	}
	c.client.mu.Lock()
	defer c.client.mu.Unlock()
	return append([]video.Library(nil), c.client.libraries...), nil
}

func (c catalog) list(ctx context.Context, path string, query url.Values, cursor string, limit int) (video.Page, error) {
	result, err := c.client.List(ctx, path, query, cursor, limit)
	return page(result), err
}

func (c catalog) ContinueWatching(ctx context.Context, cursor string, limit int) (video.Page, error) {
	return c.list(ctx, "/continue-watching", nil, cursor, limit)
}

func (c catalog) NextUp(ctx context.Context, cursor string, limit int) (video.Page, error) {
	return c.list(ctx, "/next-up", nil, cursor, limit)
}

func (c catalog) RecentlyAdded(ctx context.Context, library, cursor string, limit int) (video.Page, error) {
	return c.list(ctx, "/libraries/"+url.PathEscape(library)+"/recently-added", nil, cursor, limit)
}

func (c catalog) Browse(ctx context.Context, library, cursor string, limit int) (video.Page, error) {
	return c.list(ctx, "/libraries/"+url.PathEscape(library)+"/browse", url.Values{"sort": {"title_asc"}}, cursor, limit)
}

func (c catalog) Search(ctx context.Context, query, cursor string, limit int) (video.Page, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return video.Page{}, nil
	}
	return c.list(ctx, "/search", url.Values{"q": {query}}, cursor, limit)
}

// Seasons reads every page, because the screen shows seasons as one list.
func (c catalog) Seasons(ctx context.Context, series string) (video.Page, error) {
	var all video.Page
	cursor := ""
	for range 10 {
		result, err := c.list(ctx, "/series/"+url.PathEscape(series)+"/seasons", nil, cursor, 100)
		if err != nil {
			return video.Page{}, err
		}
		all.Items = append(all.Items, result.Items...)
		all.Scanning = all.Scanning || result.Scanning
		if result.Next == "" {
			break
		}
		cursor = result.Next
	}
	return all, nil
}

func (c catalog) Episodes(ctx context.Context, _, season, cursor string, limit int) (video.Page, error) {
	return c.list(ctx, "/seasons/"+url.PathEscape(season)+"/episodes", nil, cursor, limit)
}

func (c catalog) Item(ctx context.Context, id string) (video.Item, error) {
	item, err := c.client.Item(ctx, id)
	return matchItem(item), err
}

func (c catalog) WatchMarker(id string) func(context.Context) error {
	return c.client.watchMarker(id)
}

func (c catalog) Artwork(ctx context.Context, item video.Item, kind video.ArtKind, width, _ int) (io.ReadCloser, error) {
	revision := item.Art
	if kind == video.Backdrop {
		revision = item.Backdrop
	}
	return c.client.Artwork(ctx, item.ID, string(kind), revision, width)
}

func (c catalog) LibraryKeys(ctx context.Context, id string) ([]string, error) {
	item, err := c.client.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	c.client.mu.Lock()
	libraries := c.client.libraries
	c.client.mu.Unlock()
	if libraries == nil {
		if _, err := c.client.Libraries(ctx); err != nil {
			return nil, err
		}
		c.client.mu.Lock()
		libraries = c.client.libraries
		c.client.mu.Unlock()
	}
	keys := []string{item.LibraryID}
	for _, library := range libraries {
		if library.ID == item.LibraryID {
			keys = []string{library.Name, library.ID}
		}
	}
	return keys, nil
}

func (c catalog) Prepare(ctx context.Context, id string, languages video.Languages) (video.Playback, error) {
	key := probeKey{id, c.jellyfinFallback}
	previous := c.client.cachedProbe(key)
	info, err := c.playbackInfo(ctx, id)
	c.client.rememberProbe(key, previous.itemRevision, info, err)
	if err != nil {
		return nil, err
	}
	playback := &playback{client: c.client, info: info, languages: languages}
	playback.reporter = newReporter(c.client, id, *info.PlaySessionID)
	return playback, nil
}

type playback struct {
	client    *Client
	info      PlaybackInfo
	languages video.Languages
	reporter  *Reporter
	// sent is the last position reported to the service, so stop can
	// send a final progress sample first when playback advanced.
	sent   time.Duration
	opened bool
}

func (p *playback) sourceStart() time.Duration {
	if p.info.SourceStartMS == nil {
		return 0
	}
	return time.Duration(*p.info.SourceStartMS) * time.Millisecond
}

// Request opens the stream with the pinned root and the device header.
func (p *playback) Request(offset time.Duration) mpv.Request {
	source, _ := p.client.MediaURL(*p.info.StreamURL)
	request := mpv.Request{
		Source: source, Headers: p.client.AuthHeader(), TLSCAFile: p.client.RootFile(), NoRedirects: true,
		Start: p.sourceStart() + offset, From: p.sourceStart(),
	}
	if p.info.SourceEndMS != nil && *p.info.SourceEndMS > 0 {
		request.End = time.Duration(*p.info.SourceEndMS) * time.Millisecond
	}
	if media := p.info.Media; media != nil {
		if v := media.Video; v != nil {
			request.HDR, request.HDR10Scanout, request.HLGScanout = hdr(v)
			if rate := v.FrameRate; rate != nil && rate.Num > 0 && rate.Den > 0 {
				request.FrameRate = float64(rate.Num) / float64(rate.Den)
			}
		}
		languages := p.languages.ForOriginal(media.originalAudio())
		request.Tracks = p.tracks(media, languages)
		request.SubtitlesDisabled = strings.EqualFold(languages.Subtitles, "off") || languages.StrictSubtitles
	}
	return request
}

// tracks matches the language settings against the service's track list.
// Embedded tracks go by embedded_order. An external subtitle is added after
// load and selected by its URL.
func (p *playback) tracks(media *Media, languages video.Languages) *mpv.Tracks {
	var tracks mpv.Tracks
	for _, track := range media.AudioTracks {
		if track.EmbeddedOrder != nil && matches(track.Language, languages.Audio) {
			order := *track.EmbeddedOrder
			tracks.AudioOrder = &order
			break
		}
	}
	if languages.Subtitles != "" && !strings.EqualFold(languages.Subtitles, "off") {
		var chosen *SubtitleTrack
		for i := range media.SubtitleTracks {
			track := &media.SubtitleTracks[i]
			if (track.EmbeddedOrder == nil && track.URL == nil) || !matches(track.Language, languages.Subtitles) {
				continue
			}
			// A full subtitle beats a forced one that only covers signs.
			if chosen == nil || chosen.Forced && !track.Forced {
				chosen = track
			}
		}
		if chosen != nil {
			switch {
			case chosen.EmbeddedOrder != nil:
				order := *chosen.EmbeddedOrder
				tracks.SubtitleOrder = &order
			case chosen.URL != nil:
				if address, err := p.client.MediaURL(*chosen.URL); err == nil {
					tracks.ExternalSubtitles = []string{address}
					tracks.SelectSubtitle = address
				}
			}
		}
	}
	if tracks.AudioOrder == nil && tracks.SubtitleOrder == nil && len(tracks.ExternalSubtitles) == 0 {
		return nil
	}
	return &tracks
}

// default and language are part of the Iglo Video v1 audio track contract.
// Checked against the local Iglo-OS implementation on 2026-12-12.
func (m *Media) originalAudio() string {
	for _, track := range m.AudioTracks {
		if track.Default && track.Language != nil {
			return *track.Language
		}
	}
	if len(m.AudioTracks) > 0 && m.AudioTracks[0].Language != nil {
		return *m.AudioTracks[0].Language
	}
	return ""
}

func matches(tag *string, preference string) bool {
	return tag != nil && video.MatchesLanguage(*tag, preference)
}

func (p *playback) Logical(position time.Duration) time.Duration {
	return max(0, position-p.sourceStart())
}

func (p *playback) Check(ctx context.Context) error {
	return p.client.CheckStream(ctx, *p.info.StreamURL)
}

// Report turns player time into the item's logical offset and sends it.
func (p *playback) Report(ctx context.Context, report video.Report) error {
	position := max(0, report.Position-p.sourceStart())
	kind := string(report.Kind)
	switch report.Kind {
	case video.Resume:
		kind = "progress"
	case video.Start:
		p.opened = true
	case video.Stop:
		if !p.opened {
			return nil
		}
		if position > p.sent && report.Outcome != video.Failed {
			// The contract asks for a final progress sample before stop.
			p.reporter.Queue("progress", position, report.Paused)
		}
		return p.retryStop(ctx, position, report)
	}
	err := p.reporter.Send(ctx, kind, position, report.Paused, "")
	if err == nil && kind != "start" {
		p.sent = position
	}
	return err
}

// retryStop tries the stop a few times within ctx, so the last position is
// not lost to one dropped packet.
func (p *playback) retryStop(ctx context.Context, position time.Duration, report video.Report) error {
	err := p.reporter.Send(ctx, "stop", position, report.Paused, string(report.Outcome))
	for attempt := 0; err != nil && attempt < 2 && !errors.Is(err, video.ErrSessionClosed); attempt++ {
		select {
		case <-ctx.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
		err = p.reporter.Flush(ctx)
	}
	return err
}

// hdr chooses direct scanout for a compatible 10 bit HEVC base layer.
// Explicit color metadata takes precedence over the service's HDR hint.
func hdr(v *VideoStream) (isHDR, pqScanout, hlgScanout bool) {
	is := func(value *string, want ...string) bool {
		return value != nil && slices.Contains(want, *value)
	}
	unknownOr := func(value *string, want string) bool { return value == nil || *value == want }
	format := ""
	if v.HDRFormat != nil {
		format = *v.HDRFormat
	}
	isHDR = format == "hdr10" || format == "hdr10_plus" || format == "hlg" || format == "dolby_vision" ||
		is(v.ColorTransfer, "smpte2084", "arib-std-b67")
	pq := format == "hdr10" || format == "hdr10_plus"
	if v.ColorTransfer != nil || v.ColorPrimaries != nil {
		pq = is(v.ColorTransfer, "smpte2084") && is(v.ColorPrimaries, "bt2020") &&
			(format == "" || format == "hdr10" || format == "hdr10_plus")
	}
	hlg := (format == "hlg" || (format == "" && is(v.ColorTransfer, "arib-std-b67"))) &&
		unknownOr(v.ColorTransfer, "arib-std-b67") && unknownOr(v.ColorPrimaries, "bt2020")
	compatible := isHDR && is(v.Codec, "hevc") && is(v.bitDepth(), "10") &&
		unknownOr(v.ColorRange, "tv") && unknownOr(v.ColorSpace, "bt2020nc") && unknownOr(v.PixFmt, "yuv420p10le")
	return isHDR, compatible && pq, compatible && hlg
}

// bitDepth gives the bit depth as text, from bit_depth or from a 10 bit
// pix_fmt when bit_depth is null.
func (v *VideoStream) bitDepth() *string {
	var depth string
	switch {
	case v.BitDepth != nil:
		depth = strconv.Itoa(*v.BitDepth)
	case v.PixFmt != nil && strings.Contains(*v.PixFmt, "p10"):
		depth = "10"
	default:
		return nil
	}
	return &depth
}
