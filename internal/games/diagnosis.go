package games

import (
	"bytes"
	"errors"
	"strings"
	"sync/atomic"
)

// Reasons why Moonlight gave no picture, app list or pairing.
var (
	ErrListLate      = errors.New("Wolf took too long to send its apps")
	ErrListUnread    = errors.New("Moonlight could not list the apps")
	ErrPINExpired    = errors.New("The PIN has expired")
	ErrPairRefused   = errors.New("Wolf refused the pairing")
	ErrStreamStopped = errors.New("Moonlight stopped with an error")
	ErrNoPicture     = errors.New("Moonlight could not open the game")
)

// diagnosis reads Moonlight's log for the few lines that tell how a command
// went. The log can hold session addresses and keys, so nothing of it is kept
// longer than its line, and only the errors above come out.
//
// The lines were checked against v6.2.0 on 2026-12-31: app/cli/startstream.cpp,
// app/streaming/session.cpp, app/streaming/input/gamepad.cpp,
// app/backend/nvhttp.cpp, app/backend/nvpairingmanager.cpp and Connection.c of
// moonlight-common-c. "Request failed" is not one of them, because the search
// for hosts also writes it while a stream is fine.
type diagnosis struct {
	host  string        // as Moonlight got it, for the line that names it
	line  [1 << 10]byte // the start of a line, the rest does not matter
	used  int
	video bool  // a picture came
	ended bool  // by the player or by the host
	cause error // the first failure before that
	asked bool  // the host waits for the PIN

	// These are read while Moonlight runs.
	reads   atomic.Bool // the log comes in, in English
	streams atomic.Bool // the host sends, or is about to
	refused atomic.Bool // the host refused a request of the pairing

	// They run from Write and may be nil.
	covered  func() // at the first picture
	failed   func() // Moonlight may now wait for an OK, perhaps more than once
	waits    func() // the host waits for the PIN
	answered func() // the host has dealt with the PIN
}

func call(f func()) {
	if f != nil {
		f()
	}
}

var (
	lineEnd      = []byte("\n")
	begins       = []byte("Compiled with SDL ")       // app/main.cpp, before any command
	inputStarts  = []byte("Starting input stream...") // Connection.c, the last step before the host sends
	firstVideo   = []byte("Received first video packet")
	terminated   = []byte("Connection terminated: ")
	normalEnd    = []byte("Connection terminated: 0")
	hostEnded    = []byte("Server notified termination reason")
	playerEnded  = [][]byte{[]byte("Quit event received"), []byte("Detected quit gamepad button combo")}
	seeks        = []byte("Failed to connect to ")
	noDecoder    = []byte("Unable to initialize video decoder")
	pinWaits     = []byte("Pairing with server generation: ")
	pinPassed    = []byte("phrase=pairchallenge") // the last request
	pairRefused  = []byte(`"pair" request failed with error`)
	pairFailed   = []byte("Request failed: ")
	streamFailed = []struct {
		text  []byte
		cause error
	}{
		{[]byte("has not been paired"), ErrNotPaired},
		{[]byte("Failed to find application "), ErrNoPicture},
		{[]byte("Host returned error: "), ErrNoPicture},
		{[]byte(`"launch" request failed with error`), ErrNoPicture},
		{[]byte(`"resume" request failed with error`), ErrNoPicture},
		{noDecoder, ErrNoPicture},
		{[]byte("lacks support for decoding your chosen codec"), ErrNoPicture},
		{[]byte("missing hardware decoding support"), ErrNoPicture},
		{[]byte("SDL_InitSubSystem(SDL_INIT_VIDEO) failed: "), ErrNoPicture},
		{[]byte("SDL_CreateWindow() failed: "), ErrNoPicture},
		{[]byte("SDL Info (0): failed: "), ErrNoPicture}, // a step of the connection
		{[]byte("failed to resolve local addr: "), ErrNoPicture},
		{[]byte("stream start failed: "), ErrNoPicture},
		{[]byte("Incorrect PIN"), ErrPairRefused},
		{[]byte("Failed pairing at stage #"), ErrPairRefused},
		{[]byte("Server likely already pairing"), ErrPairRefused},
		{[]byte("Failed to parse plaincert"), ErrPairRefused},
		{[]byte("Invalid challengeresponse at stage #"), ErrPairRefused},
		{[]byte("Invalid pairingsecret at stage #"), ErrPairRefused},
		{[]byte("MITM detected"), ErrPairRefused},
	}
)

func (d *diagnosis) Write(p []byte) (int, error) {
	size := len(p)
	for len(p) > 0 {
		part, rest, whole := bytes.Cut(p, lineEnd)
		d.used += copy(d.line[d.used:], part)
		if whole {
			d.read(d.line[:d.used])
			d.used = 0
		} else {
			d.follow(d.line[:d.used]) // its end may take a while
		}
		p = rest
	}
	return size, nil
}

// close reads a last line that has no end.
func (d *diagnosis) close() {
	d.read(d.line[:d.used])
	clear(d.line[:])
	d.used = 0
}

// follow tells how far Moonlight is. It may see a line more than once.
func (d *diagnosis) follow(line []byte) {
	if bytes.Contains(line, begins) {
		d.reads.Store(true)
	}
	if bytes.Contains(line, inputStarts) {
		d.streams.Store(true)
	}
	if bytes.Contains(line, firstVideo) {
		d.streams.Store(true)
		d.video, d.cause = true, nil
		call(d.covered)
	}
}

func (d *diagnosis) read(line []byte) {
	d.follow(line)
	if d.cause != nil {
		return // the first reason counts, what follows comes from it
	}
	for _, end := range playerEnded {
		d.ended = d.ended || bytes.Contains(line, end)
	}
	if d.video {
		d.ended = d.ended || bytes.Contains(line, hostEnded)
		if at := bytes.Index(line, terminated); at >= 0 && !bytes.HasPrefix(line[at:], normalEnd) || bytes.Contains(line, noDecoder) {
			call(d.failed)
		}
	}
	if d.video || d.ended {
		return
	}
	if d.waits != nil {
		d.pairs(line)
	}
	if at := bytes.Index(line, terminated); at >= 0 {
		if !bytes.HasPrefix(line[at:], normalEnd) {
			d.fail(ErrNoPicture)
		}
		return
	}
	// Other programs have a line that begins like this one.
	if at := bytes.Index(line, seeks); at >= 0 && strings.HasPrefix(string(line[at+len(seeks):]), d.host) {
		d.fail(ErrHostOffline)
		return
	}
	for _, known := range streamFailed {
		if bytes.Contains(line, known.text) {
			d.fail(known.cause)
			return
		}
	}
}

func (d *diagnosis) fail(cause error) {
	d.cause = cause
	call(d.failed)
	call(d.answered)
}

// pairs reads a line of a pairing.
func (d *diagnosis) pairs(line []byte) {
	switch {
	case bytes.Contains(line, pinWaits):
		d.asked = true
		d.waits()
	case !d.asked: // the search for the host
	case bytes.Contains(line, pinPassed):
		d.answered()
	case bytes.Contains(line, pairRefused):
		d.refused.Store(true)
		d.fail(ErrPairRefused)
	case bytes.Contains(line, pairFailed):
		d.fail(ErrPairRefused)
	}
}
