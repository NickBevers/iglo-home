package app

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/NickBevers/iglo-home/internal/mpv"
	"github.com/NickBevers/iglo-home/internal/video"
)

// seekEndGuard is how much playback must follow a seek before the end of
// the file counts as the natural end. mpv keeps bounded seeks two seconds
// short of the end, so playing out that rest still counts.
const seekEndGuard = time.Second

// playReport turns mpv events into reports and sends them in order on one
// goroutine. A seek is sent once it lands and before any later report.
// Samples stop while a seek is in flight, so a jump never reads as forward
// playback.
type playReport struct {
	playback video.Playback
	// fatal runs once when the provider says the session or the sign in
	// is gone. Playback should stop.
	fatal func(error)

	mu      sync.Mutex
	start   video.Report
	state   video.Report
	queue   []video.Report
	held    []video.Report
	playing bool
	// movedSinceSeek is set when a position arrived after the last seek
	// started.
	movedSinceSeek bool
	seeking        bool
	landed         bool
	seeked         bool
	lastSeek       time.Duration
	endReason      string
	failure        error
	wake           chan struct{}
	ready          chan struct{}
}

func newPlayReport(playback video.Playback, offset time.Duration, fatal func(error)) *playReport {
	return &playReport{
		playback: playback, fatal: fatal, state: video.Report{Position: offset},
		wake: make(chan struct{}, 1), ready: make(chan struct{}, 1),
	}
}

func (r *playReport) push(kind video.ReportKind) {
	report := r.state
	report.Kind = kind
	r.queue = append(r.queue, report)
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

func (r *playReport) inFlight() bool { return r.seeking || r.landed }

// landSeek queues the landed seek, then what waited behind it.
func (r *playReport) landSeek() {
	r.landed, r.seeking, r.movedSinceSeek = false, false, false
	r.push(video.Seek)
	r.seeked, r.lastSeek = true, r.state.Position
	for _, held := range r.held {
		held.Position = r.state.Position
		r.queue = append(r.queue, held)
	}
	r.held = nil
}

// observe runs in the mpv loop and must return promptly.
func (r *playReport) observe(event mpv.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch event.Kind {
	case mpv.PlaybackStarted:
		if r.playing {
			return
		}
		r.playing = true
		r.start = r.state
		r.start.Kind = video.Start
		select {
		case r.ready <- struct{}{}:
		default:
		}
		return
	case mpv.EndFile:
		r.endReason = event.Reason
		return
	}
	// Until playback starts, positions and pauses belong to loading.
	if !r.playing {
		return
	}
	switch event.Kind {
	case mpv.Seek:
		r.seeking, r.movedSinceSeek = true, false
	case mpv.SeekLanded:
		if r.seeking {
			r.seeking, r.landed = false, true
			// mpv may have sent the new position before the seek landed.
			// While paused no later position follows, so land on it now.
			if r.movedSinceSeek {
				r.landSeek()
			}
		}
	case mpv.PropertyChanged:
		switch event.Property {
		case "time-pos":
			var seconds *float64
			if json.Unmarshal(event.Data, &seconds) == nil && seconds != nil && *seconds >= 0 {
				r.state.Position = time.Duration(*seconds * float64(time.Second))
				r.movedSinceSeek = r.seeking || r.movedSinceSeek
				if r.landed {
					r.landSeek()
				}
			}
		case "pause":
			var paused bool
			if json.Unmarshal(event.Data, &paused) == nil && paused != r.state.Paused {
				r.state.Paused = paused
				kind := video.Resume
				if paused {
					kind = video.Pause
				}
				if r.inFlight() {
					report := r.state
					report.Kind = kind
					r.held = append(r.held, report)
				} else {
					r.push(kind)
				}
			}
		}
	}
}

// sample queues a progress report unless a seek is still moving. A seek
// that landed without a new position lands at the latest one, so samples
// never stop, also while paused.
func (r *playReport) sample() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.landed {
		r.landSeek()
	}
	if !r.seeking {
		r.push(video.Progress)
	}
}

// send reports the queue in order. Providers retry failed writes
// themselves, so each report is handed over once.
func (r *playReport) send(ctx context.Context) {
	for {
		r.mu.Lock()
		if len(r.queue) == 0 || r.failure != nil {
			r.mu.Unlock()
			return
		}
		next := r.queue[0]
		r.queue = r.queue[1:]
		r.mu.Unlock()
		err := r.playback.Report(ctx, next)
		if errors.Is(err, video.ErrSessionClosed) || errors.Is(err, video.ErrSignedOut) {
			r.mu.Lock()
			first := r.failure == nil
			r.failure = err
			r.mu.Unlock()
			if first && r.fatal != nil {
				r.fatal(err)
			}
			return
		}
	}
}

// run sends start once playback started, then samples every interval
// until ctx ends. It reports whether start was sent.
func (r *playReport) run(ctx context.Context, interval time.Duration) bool {
	select {
	case <-ctx.Done():
	case <-r.ready:
	}
	r.mu.Lock()
	if !r.playing {
		r.mu.Unlock()
		return false
	}
	r.queue = append([]video.Report{r.start}, r.queue...)
	r.mu.Unlock()
	if ctx.Err() != nil {
		return true
	}
	r.send(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return true
		case <-r.wake:
		case <-ticker.C:
			r.sample()
		}
		r.send(ctx)
	}
}

// finish sends what is still queued, in order, then the stop. A seek that
// never reported its landing is sent as landed at the last position.
func (r *playReport) finish(ctx context.Context, failed bool) {
	r.mu.Lock()
	if r.inFlight() {
		r.landSeek()
	}
	r.mu.Unlock()
	r.send(ctx)
	r.mu.Lock()
	if r.failure != nil {
		r.mu.Unlock()
		return
	}
	final := r.state
	final.Kind = video.Stop
	switch {
	case failed:
		final.Outcome = video.Failed
	case r.playing && r.endReason == "eof" && (!r.seeked || final.Position-r.lastSeek > seekEndGuard):
		final.Outcome = video.Ended
	default:
		final.Outcome = video.Stopped
	}
	r.mu.Unlock()
	_ = r.playback.Report(ctx, final)
}

func (r *playReport) position() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state.Position
}

func (r *playReport) err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failure
}
