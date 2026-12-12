// Package video holds what the Films and series screens need from a video
// service. Jellyfin and Iglo Video each provide it, so the screens stay the
// same whichever one the config picks.
package video

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
)

// Kind is the kind of a catalogue row.
type Kind string

const (
	Film    Kind = "film"
	Series  Kind = "series"
	Season  Kind = "season"
	Episode Kind = "episode"
)

// Item is one catalogue row. Numbers are zero when unknown.
type Item struct {
	ID          string
	Kind        Kind
	Title       string
	SeriesID    string
	SeriesTitle string
	Revision    string
	Overview    string
	Year        int
	Season      int
	Episode     int
	Resume      time.Duration
	// Duration is zero when unknown.
	Duration time.Duration
	Watched  bool
	// ProviderIDs identify this item, including the episode itself for episodes.
	ProviderIDs map[string]string
	// Numbered means both the season and episode numbers are known.
	Numbered bool
	// Art identifies the current primary image and changes when the image
	// changes. HasArt says whether the service lists a primary image at
	// all, because a listed image can have an empty tag.
	Art    string
	HasArt bool
	// Backdrop and HasBackdrop do the same for the first wide image.
	Backdrop    string
	HasBackdrop bool
}

// ArtKind picks an image of an item.
type ArtKind string

const (
	Primary  ArtKind = "primary"
	Backdrop ArtKind = "backdrop"
)

// Library kinds. Other kinds are empty.
const (
	FilmLibrary   = "films"
	SeriesLibrary = "series"
)

type Library struct {
	ID   string
	Name string
	Kind string
}

// Page is one page of a list. Next is empty on the last page. Offset and
// Total count rows when the provider pages by position; Total is zero
// when the provider pages by cursor.
type Page struct {
	Items    []Item
	Next     string
	Scanning bool
	Offset   int
	Total    int
}

type Languages struct {
	Audio     string
	Subtitles string
}

var (
	// ErrSignedOut means the TV has to sign in or pair again.
	ErrSignedOut = errors.New("sign in first")
	// ErrUnavailable marks a service that is up but cannot read its media.
	// The screen keeps what it showed before.
	ErrUnavailable = errors.New("library unavailable")
	// ErrSessionClosed means the play session or its media is gone. The
	// screen prepares playback again and reopens it at the same offset.
	ErrSessionClosed = errors.New("play session closed")
	// ErrUnplayable means the provider explicitly declined this item.
	ErrUnplayable = errors.New("video is unplayable")
)

// SignedOut reports whether err means the TV must sign in again. Besides
// ErrSignedOut it accepts an error with SignedOut() true, which a provider
// can return where only the dashboard should send the viewer to sign in.
func SignedOut(err error) bool {
	if errors.Is(err, ErrSignedOut) {
		return true
	}
	var soft interface{ SignedOut() bool }
	return errors.As(err, &soft) && soft.SignedOut()
}

// RetryAfter is an error that says how long to wait before trying again.
type RetryAfter interface {
	RetryAfter() time.Duration
}

// Provider is a video service the TV can sign in to.
type Provider interface {
	// Name is the service name shown on the home card.
	Name() string
	// Catalog returns the signed in catalogue, or ErrSignedOut.
	Catalog(ctx context.Context) (Catalog, error)
	BeginSignIn(ctx context.Context) (SignIn, error)
	// FinishSignIn checks the code once. It saves the credential and
	// returns true after approval.
	FinishSignIn(ctx context.Context, signIn SignIn) (bool, error)
}

// SignIn is a code the viewer approves elsewhere.
type SignIn struct {
	Code, CodeLabel, Instructions string
	Address                       string
	// PollAfter is zero when the viewer checks by hand.
	PollAfter time.Duration
	// Expires is the service's deadline, for display only.
	Expires time.Time
	Title   string
	Notice  string
	Waiting string
	Secret  any
}

// Catalog reads one signed in catalogue.
type Catalog interface {
	Libraries(ctx context.Context) ([]Library, error)
	ContinueWatching(ctx context.Context, cursor string, limit int) (Page, error)
	NextUp(ctx context.Context, cursor string, limit int) (Page, error)
	RecentlyAdded(ctx context.Context, library, cursor string, limit int) (Page, error)
	Browse(ctx context.Context, library, cursor string, limit int) (Page, error)
	Search(ctx context.Context, query, cursor string, limit int) (Page, error)
	Seasons(ctx context.Context, series string) (Page, error)
	Episodes(ctx context.Context, series, season, cursor string, limit int) (Page, error)
	Item(ctx context.Context, id string) (Item, error)
	// Artwork returns an image of the item at no less than the given size
	// where the service has it. The caller closes it.
	Artwork(ctx context.Context, item Item, kind ArtKind, width, height int) (io.ReadCloser, error)
	// LibraryKeys lists the names and IDs that language settings can use
	// for the library of an item, nearest first.
	LibraryKeys(ctx context.Context, id string) ([]string, error)
	Prepare(ctx context.Context, id string, languages Languages) (Playback, error)
}

// ReportKind is a playback event.
type ReportKind string

const (
	Start    ReportKind = "start"
	Progress ReportKind = "progress"
	Pause    ReportKind = "pause"
	// Resume follows the end of a pause.
	Resume ReportKind = "resume"
	Seek   ReportKind = "seek"
	Stop   ReportKind = "stop"
)

type Outcome string

const (
	Ended   Outcome = "ended"
	Stopped Outcome = "stopped"
	Failed  Outcome = "failed"
)

// Report is a playback event. Position is the player's time in the file.
type Report struct {
	Kind     ReportKind
	Position time.Duration
	Paused   bool
	Outcome  Outcome
}

// Playback is one prepared play session.
type Playback interface {
	// Request returns what mpv opens, starting at offset into the item.
	Request(offset time.Duration) mpv.Request
	// Report sends one event. Providers can ignore kinds they don't use.
	// ErrSessionClosed means the screen must prepare playback again.
	Report(ctx context.Context, report Report) error
	// Logical turns the player's time in the file into the offset into
	// the item that Request takes.
	Logical(position time.Duration) time.Duration
	// Check is called after the player stopped with an error. It returns
	// ErrSessionClosed when the session or its media is gone.
	Check(ctx context.Context) error
}
