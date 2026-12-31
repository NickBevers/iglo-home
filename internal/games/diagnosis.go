package games

import (
	"bytes"
	"errors"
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
// app/cli/pair.cpp, app/streaming/session.cpp, app/streaming/input/gamepad.cpp
// and app/backend/nvpairingmanager.cpp. "Request failed" is not one of them,
// because the search for hosts also writes it while a stream is fine.
type diagnosis struct {
	line  [1 << 10]byte // the start of a line, the rest does not matter
	used  int
	video bool  // a picture came
	ended bool  // by the player or by the host
	cause error // the first failure before that

	// These two are read while Moonlight runs.
	reads   atomic.Bool // the log comes in, in English
	streams atomic.Bool // the host sends, or is about to
	covered func()      // runs at the first picture, may be nil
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
	streamFailed = []struct {
		text  []byte
		cause error
	}{
		{[]byte("has not been paired"), ErrNotPaired},
		{[]byte("Failed to connect to "), ErrHostOffline},
		{[]byte("Failed to find application "), ErrNoPicture},
		{[]byte("Host returned error: "), ErrNoPicture},
		{[]byte("Unable to initialize video decoder"), ErrNoPicture},
		{[]byte("Incorrect PIN"), ErrPairRefused},
		{[]byte("Failed pairing at stage #"), ErrPairRefused},
		{[]byte("Server likely already pairing"), ErrPairRefused},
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
		if d.video, d.cause = true, nil; d.covered != nil {
			d.covered()
		}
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
	}
	if d.video || d.ended {
		return
	}
	if at := bytes.Index(line, terminated); at >= 0 {
		if !bytes.HasPrefix(line[at:], normalEnd) {
			d.cause = ErrNoPicture
		}
		return
	}
	for _, known := range streamFailed {
		if bytes.Contains(line, known.text) {
			d.cause = known.cause
			return
		}
	}
}
