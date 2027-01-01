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
	ErrLost          = errors.New("The connection to the game was lost")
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
	video bool  // a packet of the picture came
	ended bool  // by the player or by the host
	quits bool  // the host said that it ends, and not for an error
	cause error // the first failure before that
	stuck bool  // the connection gave up while it started, whatever the picture does
	lost  bool  // the connection broke after the picture
	asked bool  // the host waits for the PIN

	// These are read while Moonlight runs.
	reads   atomic.Bool // the log comes in, in English
	streams atomic.Bool // the host sends, or is about to
	refused atomic.Bool // the host refused a request of the pairing

	// They run from Write and may be nil.
	covered func() // at the first picture
	taken   func() // the screen has the mode of the stream, perhaps more than once
	failed  func() // Moonlight may now wait for an OK, perhaps more than once
	waits   func() // the host waits for the PIN
	passed  func() // the PIN was right, and the last request is on its way
}

func call(f func()) {
	if f != nil {
		f()
	}
}

var (
	lineEnd     = []byte("\n")
	begins      = []byte("Compiled with SDL ")       // app/main.cpp, before any command
	inputStarts = []byte("Starting input stream...") // Connection.c, the last step before the host sends
	firstVideo  = []byte("Received first video packet")
	terminated  = []byte("Connection terminated: ")
	hostEnded   = []byte("Server notified termination reason: ")
	modeSet     = []byte("CRTC size after modesetting: ") // drm.cpp, after the first buffer of SDL
	playerEnded = [][]byte{[]byte("Quit event received"), []byte("Detected quit gamepad button combo")}
	seeks       = []byte("Failed to connect to ")
	noDecoder   = []byte("Unable to initialize video decoder")
	pinWaits    = []byte("Pairing with server generation: ")
	pinPassed   = []byte("phrase=pairchallenge") // the last request
	pairRefused = []byte(`"pair" request failed with error`)
	// A step of the connection. Video can come before the last ones have failed,
	// because that starts before sound and input.
	stepFailed   = [][]byte{[]byte("SDL Info (0): failed: "), []byte("failed to resolve local addr: "), []byte("stream start failed: ")}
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
		if d.streams.Store(true); !d.stuck {
			d.video, d.cause = true, nil
			call(d.covered)
		}
	}
}

func (d *diagnosis) read(line []byte) {
	d.follow(line)
	for _, step := range stepFailed {
		if !d.ended && bytes.Contains(line, step) {
			d.stuck = true
			d.fail(ErrNoPicture)
			return
		}
	}
	if bytes.Contains(line, modeSet) {
		call(d.taken)
	}
	if at := bytes.Index(line, hostEnded); at >= 0 {
		d.quits = d.quits || intended(string(line[at+len(hostEnded):]))
	}
	d.ended = d.ended || d.quits && d.video
	if at := bytes.Index(line, terminated); at >= 0 {
		d.terminate(string(line[at+len(terminated):]))
		return
	}
	if d.cause != nil {
		return // the first reason counts, what follows comes from it
	}
	for _, end := range playerEnded {
		d.ended = d.ended || bytes.Contains(line, end)
	}
	if d.video && bytes.Contains(line, noDecoder) {
		call(d.failed)
	}
	if d.video || d.ended {
		return
	}
	if d.waits != nil {
		d.pairs(line)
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

// intended reports whether the host ends the stream without an error. Moonlight
// takes only these two for that, one for each form of the message. Others, such
// as 0x800e9403 for a frame that the host cannot convert, are failures.
//
// Checked on 2027-01-01 in ControlStream.c of Moonlight Qt v6.2.0.
func intended(reason string) bool {
	reason = strings.TrimSpace(reason)
	return reason == "0x80030023" || reason == "0x0100"
}

// terminate reads the code of a connection that ended. Every code but 0 opens a
// window, and a packet that comes later does not close that.
//
// Checked on 2027-01-01 against Limelight.h, VideoStream.c and ControlStream.c of
// Moonlight Qt v6.2.0. With -100 no packet came, and with -101 and -102 no whole
// frame.
func (d *diagnosis) terminate(code string) {
	code, _, _ = strings.Cut(strings.TrimSpace(code), " ")
	unseen := code == "-100" || code == "-101" || code == "-102"
	switch {
	case code == "0":
	case !d.video && !d.ended, unseen && (d.quits || !d.ended):
		d.stuck = true
		d.fail(ErrNoPicture)
	case d.video:
		d.lost = d.lost || !d.ended
		call(d.failed)
	}
}

func (d *diagnosis) fail(cause error) {
	d.cause = cause
	call(d.failed)
}

// reason is why there is nothing to see, or nil after a normal end.
func (d *diagnosis) reason() error {
	if d.cause == nil && d.lost {
		return ErrLost
	}
	return d.cause
}

// pairs reads a line of a pairing. "Request failed" says nothing here either.
// The search for hosts can still wait for another one.
func (d *diagnosis) pairs(line []byte) {
	switch {
	case bytes.Contains(line, pinWaits):
		d.asked = true
		d.waits()
	case !d.asked: // the search for the host
	case bytes.Contains(line, pinPassed):
		call(d.passed)
	case bytes.Contains(line, pairRefused):
		d.refused.Store(true)
		d.fail(ErrPairRefused)
	}
}
