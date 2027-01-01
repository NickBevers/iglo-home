package games

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NickBevers/iglo-home/internal/display"
)

// secret stands for what a real log holds. It may never come out.
const secret = "rtsp://192.0.2.7:48010/ key 0123456789abcdef"

func logged(lines ...string) string {
	script := "[ \"$LC_ALL\" = C.UTF-8 ] || exit 77\n"
	for _, line := range append([]string{"00:00:00 - Qt Info: " + secret}, lines...) {
		script += fmt.Sprintf("printf '%%s\\n' '%s' >&2\n", line)
	}
	return script
}

func TestStreamTellsWhyNoPictureCame(t *testing.T) {
	const (
		video = "00:00:04 - SDL Info (0): Received first video packet after 40 ms"
		quit  = "00:00:09 - SDL Info (0): Quit event received"
		combo = "00:00:08 - SDL Info (0): Detected quit gamepad button combo"
		host  = "00:00:08 - SDL Info (0): Server notified termination reason: 0x0100"
		zero  = "00:00:08 - SDL Error (0): Connection terminated: 0"
		lost  = "00:00:08 - SDL Error (0): Connection terminated: -1"

		closed    = "00:00:08 - SDL Info (0): Server notified termination reason: 0x80030023"
		convert   = "00:00:08 - SDL Info (0): Server notified termination reason: 0x800e9403"
		protected = "00:00:08 - SDL Info (0): Server notified termination reason: 0x800e9302"
	)
	for name, tc := range map[string]struct {
		lines []string
		exit  int
		want  error
	}{
		"not paired":           {[]string{"qrc:/gui/CliStartStreamSegue.qml:34: Computer wolf has not been paired. Please open Moonlight to pair before streaming."}, 0, ErrNotPaired},
		"no host":              {[]string{"Failed to connect to wolf.example"}, 0, ErrHostOffline},
		"no app":               {[]string{"Failed to find application Garden"}, 0, ErrNoPicture},
		"refused":              {[]string{"Request failed: 503 busy", "Host returned error: busy (Error 503)"}, 0, ErrNoPicture},
		"lost before video":    {[]string{"SDL Error (0): Connection terminated: -100", quit}, 0, ErrNoPicture},
		"host quits at once":   {[]string{host, "SDL Error (0): Connection terminated: -102", quit}, 0, ErrNoPicture},
		"no decoder":           {[]string{"Unable to initialize video decoder. Please check your settings.", quit}, 0, ErrNoPicture},
		"long line":            {[]string{"Host returned error: " + strings.Repeat("x", 9000)}, 0, ErrNoPicture},
		"known and a code":     {[]string{"Failed to connect to wolf.example"}, 1, ErrHostOffline},
		"crash":                {[]string{video}, 1, ErrStreamStopped},
		"QML does not start":   {nil, 255, ErrStreamStopped},
		"player ends":          {[]string{video, combo, quit}, 0, nil},
		"player ends, code":    {[]string{video, quit}, 1, nil},
		"player ends early":    {[]string{quit, "Host returned error: gone"}, 0, nil},
		"host ends":            {[]string{video, host, zero, quit}, 0, nil},
		"host ends, code":      {[]string{video, host, zero}, 1, nil},
		"lost after video":     {[]string{video, lost, quit}, 0, ErrLost},
		"lost, with a code":    {[]string{video, lost}, 1, ErrLost},
		"player, then lost":    {[]string{video, combo, quit, lost}, 0, nil},
		"host, then lost":      {[]string{video, host, lost}, 0, nil},
		"host, late packet":    {[]string{host, video, lost}, 0, nil},
		"host, packet, code":   {[]string{host, video, zero}, 1, nil},
		"host, never a frame":  {[]string{host, video, "SDL Error (0): Connection terminated: -102"}, 0, ErrNoPicture},
		"host, long form":      {[]string{video, closed, zero, quit}, 0, nil},
		"host, long, packet":   {[]string{closed, video, zero}, 1, nil},
		"host fails":           {[]string{convert, "SDL Error (0): Connection terminated: -104", quit}, 0, ErrNoPicture},
		"host fails, packet":   {[]string{convert, video, "SDL Error (0): Connection terminated: -104", quit}, 0, ErrLost},
		"protected, packet":    {[]string{protected, video, "SDL Error (0): Connection terminated: -103", quit}, 0, ErrLost},
		"other, packet":        {[]string{"SDL Info (0): Server notified termination reason: 0x80030024", video, "SDL Error (0): Connection terminated: -2147287004", quit}, 0, ErrLost},
		"host fails later":     {[]string{video, convert, "SDL Error (0): Connection terminated: -104", quit}, 0, ErrLost},
		"never a frame":        {[]string{video, "SDL Error (0): Connection terminated: -101", quit}, 0, ErrNoPicture},
		"unknown":              {[]string{"Something new went wrong"}, 0, nil},
		"nothing":              {nil, 0, nil},
		"a failure, then fine": {[]string{"Failed to connect to a service", video, quit}, 0, nil},
		"search for hosts":     {[]string{"Request failed: 404 Not found"}, 0, nil},
		"screen of SDL":        {[]string{video, quit, "SDL Error (5): Could not restore CRTC"}, 0, nil},
		"no screen":            {[]string{"SDL Error (0): SDL_InitSubSystem(SDL_INIT_VIDEO) failed: kmsdrm not available"}, 0, ErrNoPicture},
	} {
		t.Run(name, func(t *testing.T) {
			client := fakeClient(t, logged(tc.lines...)+fmt.Sprintf("exit %d\n", tc.exit), nilHandoff)
			err := client.PlayGame(t.Context(), App{Name: "Garden"}, display.Picture{})
			if !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
				t.Fatalf("PlayGame = %v. Want %v", err, tc.want)
			}
			if err != nil && (strings.Contains(err.Error(), "192.0.2.7") || strings.Contains(err.Error(), "qrc")) {
				t.Fatal("the error holds a line of the log")
			}
		})
	}
}

func nilHandoff(run func() error) error { return run() }

func TestDiagnosisReadsLinesInPieces(t *testing.T) {
	var d diagnosis
	for _, part := range []string{"Failed to conn", "ect to wolf", "\nQuit event rece", "ived"} {
		if n, err := d.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	d.close()
	if d.cause != ErrHostOffline {
		t.Fatalf("cause = %v", d.cause)
	}
	if d.line != [len(d.line)]byte{} {
		t.Fatal("the log is still in memory")
	}
	flood := []byte(strings.Repeat(secret, 100))
	if n := testing.AllocsPerRun(10, func() { _, _ = d.Write(flood) }); n != 0 {
		t.Fatalf("a long log takes memory: %.0f", n)
	}
}

func TestPlayerWhoStopsSeesNoError(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	client := fakeClient(t, logged("Failed to connect to wolf.example")+"exec sleep 30\n", func(run func() error) error {
		time.AfterFunc(200*time.Millisecond, cancel)
		return run()
	})
	if err := client.Play(ctx, App{Name: "Steam"}, display.Picture{}); err != context.Canceled {
		t.Fatalf("Play = %v", err)
	}
}

func TestListThatIsLateHasAName(t *testing.T) {
	client := fakeClient(t, "exec sleep 30\n", nilHandoff)
	client.listLimit = 100 * time.Millisecond
	if _, err := client.Apps(t.Context()); err != ErrListLate {
		t.Fatalf("Apps = %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	client.listLimit = time.Minute
	if _, err := client.Apps(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Apps for a page that is gone = %v", err)
	}
	client = fakeClient(t, "exit 3\n", nilHandoff)
	var exit *exec.ExitError
	if _, err := client.Apps(t.Context()); !errors.Is(err, ErrListUnread) || !errors.As(err, &exit) {
		t.Fatalf("Apps = %v", err)
	}
}

func TestLateServiceHasAName(t *testing.T) {
	hold := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush() // the reply begins and never ends
		}
		<-hold
	}))
	defer server.Close()
	defer close(hold)
	catalog, err := NewCatalog(server.URL, "token", testCA(t, server))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := catalog.Prepare(ctx, "game", "request", LaunchOptions{}); err != ErrCatalogOffline {
		t.Fatalf("Prepare = %v", err)
	}
	ctx, cancel = context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := catalog.Systems(ctx); err != ErrCatalogOffline {
		t.Fatalf("Systems = %v", err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if _, err := catalog.Systems(ctx); err != context.Canceled {
		t.Fatalf("Systems for a page that is gone = %v", err)
	}
}

// A question of Moonlight that nobody can see must not hold the screen. The
// limit only counts when the log says that there is no stream.
func TestStreamThatNeverComes(t *testing.T) {
	const begins, input, video = "00:00:00 - SDL Info (0): Compiled with SDL 2.32.4", "00:00:02 - SDL Info (0): Starting input stream...", "00:00:03 - SDL Info (0): Received first video packet after 100 ms"
	for name, tc := range map[string]struct {
		lines   []string
		want    error
		covered bool
	}{
		"a question":     {[]string{begins}, ErrNoPicture, false},
		"about to send":  {[]string{begins, input}, nil, true},
		"on screen":      {[]string{begins, input, video}, nil, true},
		"another log":    {[]string{"00:00:00 - SDL Info (0): Gebouwd met SDL"}, nil, true},
		"no log at all":  {nil, nil, true},
		"video, no rest": {[]string{video}, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := fakeClient(t, logged(tc.lines...)+"exec sleep 2\n", nilHandoff)
			client.startLimit = time.Second
			var covered atomic.Bool
			err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{Covered: func() { covered.Store(true) }})
			if err != tc.want || covered.Load() != tc.covered {
				t.Errorf("Play = %v, covered %v", err, covered.Load())
			}
		})
	}
}

// The page may only go black when the stream has the screen, which is not at the
// first packet. Moonlight can make its renderer a second time.
func TestPictureIsTaken(t *testing.T) {
	const video, mode = "00:00:03 - SDL Info (0): Received first video packet after 100 ms", "00:00:03 - SDL Info (0): CRTC size after modesetting: 1920x1080"
	for name, tc := range map[string]struct {
		lines []string
		taken bool
	}{
		"mode set":      {[]string{video, mode}, true},
		"set twice":     {[]string{video, mode, mode}, true},
		"before packet": {[]string{mode, video}, true},
		"only a packet": {[]string{video}, false},
		"nothing":       {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			client := fakeClient(t, logged(tc.lines...), nil)
			client.options.StreamHandoff = func(picture display.Picture, run func() error) error {
				select {
				case <-picture.Taken:
					t.Error("taken before the start")
				default:
				}
				err := run()
				taken := false
				select {
				case <-picture.Taken:
					taken = true
				default:
				}
				if taken != tc.taken {
					t.Errorf("taken %v", taken)
				}
				return err
			}
			for _, play := range []func(context.Context, App, display.Picture) error{client.Play, client.PlayGame} {
				if err := play(t.Context(), App{Name: "Garden"}, display.Picture{}); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// Nobody sees the window in which Moonlight tells what went wrong, so nobody
// presses its OK. The start limit is too long for these to pass by it.
func TestUnseenWindowEnds(t *testing.T) {
	const begins, video = "00:00:00 - SDL Info (0): Compiled with SDL 2.32.4", "00:00:03 - SDL Info (0): Received first video packet after 100 ms"
	for name, tc := range map[string]struct {
		lines []string
		want  error
	}{
		"no host":        {[]string{"qrc:/gui/CliStartStreamSegue.qml:34: Failed to connect to wolf.example"}, ErrHostOffline},
		"not paired":     {[]string{"Computer wolf has not been paired. Please open Moonlight to pair before streaming."}, ErrNotPaired},
		"no app":         {[]string{"Failed to find application Garden"}, ErrNoPicture},
		"refused":        {[]string{"Host returned error: busy (Error 503)"}, ErrNoPicture},
		"launch fails":   {[]string{`00:00:01 - Qt Warning: "launch" request failed with error: QNetworkReply::InternalServerError`}, ErrNoPicture},
		"resume fails":   {[]string{`00:00:01 - Qt Warning: "resume" request failed with error: QNetworkReply::TimeoutError`}, ErrNoPicture},
		"handshake":      {[]string{"00:00:01 - SDL Info (0): Starting RTSP handshake...", "00:00:02 - SDL Info (0): failed: 10060"}, ErrNoPicture},
		"name":           {[]string{"00:00:01 - SDL Info (0): failed to resolve local addr: 101"}, ErrNoPicture},
		"input":          {[]string{"00:00:01 - SDL Info (0): Starting input stream...", "00:00:02 - SDL Info (0): Input stream start failed: 1"}, ErrNoPicture},
		"no video comes": {[]string{"00:00:01 - SDL Info (0): Starting input stream...", "00:00:12 - SDL Error (0): Connection terminated: -100"}, ErrNoPicture},
		"no decoder":     {[]string{"Unable to initialize video decoder. Please check your streaming settings and try again."}, ErrNoPicture},
		"hardware":       {[]string{"cannot be satisfied due to missing hardware decoding support on this PC"}, ErrNoPicture},
		"codec":          {[]string{"This PC GPU lacks support for decoding your chosen codec."}, ErrNoPicture},
		"no window":      {[]string{"00:00:02 - SDL Error (0): SDL_CreateWindow() failed: no mode"}, ErrNoPicture},
		"lost later":     {[]string{video, "00:09:12 - SDL Error (0): Connection terminated: -1", "Quit event received"}, ErrLost},
		"early video":    {[]string{video, "00:00:03 - SDL Info (0): Audio stream start failed: 1"}, ErrNoPicture},
		"video, input":   {[]string{video, "00:00:03 - SDL Info (0): Input stream start failed: 1"}, ErrNoPicture},
		"late video":     {[]string{"00:00:03 - SDL Info (0): Audio stream start failed: 1", video}, ErrNoPicture},
		"late packet":    {[]string{"00:00:03 - SDL Error (0): Connection terminated: -1", video}, ErrNoPicture},
		"found, no luck": {[]string{"Failed to connect to wolf.example", "00:00:03 - SDL Error (0): Connection terminated: -1", video}, ErrNoPicture},
		"no whole frame": {[]string{video, "00:00:13 - SDL Error (0): Connection terminated: -101"}, ErrNoPicture},
		"decoder later":  {[]string{video, "Unable to initialize video decoder. Please check your streaming settings and try again."}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := fakeClient(t, logged(append([]string{begins}, tc.lines...)...)+"exec sleep 30\n", nil)
			client.failedLimit = 200 * time.Millisecond
			began := time.Now()
			if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{}); err != tc.want {
				t.Errorf("Play = %v. Want %v", err, tc.want)
			}
			if took := time.Since(began); took > 15*time.Second {
				t.Error("held the screen for", took)
			}
		})
	}
}

// These lines are in the log of a good start, which may be slow.
func TestSlowStartGoesOn(t *testing.T) {
	const begins, video = "00:00:00 - SDL Info (0): Compiled with SDL 2.32.4", "00:00:03 - SDL Info (0): Received first video packet after 100 ms"
	for name, lines := range map[string][]string{
		"screen of SDL":   {"00:00:01 - SDL Error (5): Could not restore CRTC"},
		"another service": {"Failed to connect to socket /run/dbus"},
		"other hosts":     {"Request failed: 404 Not found", `"serverinfo" request failed with error: QNetworkReply::TimeoutError`},
		"a second window": {"SDL_CreateWindow() failed with platform flags: no mode"},
		"new decoder":     {video, "SDL Error (0): Recreating renderer by internal request", "SDL Error (5): Could not restore CRTC"},
		"soon better":     {"Failed to connect to wolf.example", video},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := fakeClient(t, logged(append([]string{begins}, lines...)...)+"sleep 1.5\n"+logged(video, "Quit event received")+": > \"$0.end\"\n", nil)
			client.failedLimit = 400 * time.Millisecond
			var covered atomic.Bool
			err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{Covered: func() { covered.Store(true) }})
			if err != nil || !covered.Load() {
				t.Errorf("Play = %v, picture %v", err, covered.Load())
			}
			if _, err := os.Stat(client.options.Executable + ".end"); err != nil {
				t.Error("the game was stopped")
			}
		})
	}
}

// With a window the player can read what went wrong, and closes it.
func TestWindowWaitsForItsOK(t *testing.T) {
	client := fakeClient(t, logged("Failed to connect to wolf.example")+"sleep 1\n: > \"$0.end\"\n", nil)
	client.options.DRM, client.failedLimit = false, 100*time.Millisecond
	if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{}); err != ErrHostOffline {
		t.Errorf("Play = %v", err)
	}
	if _, err := os.Stat(client.options.Executable + ".end"); err != nil {
		t.Error("the window was closed")
	}
}

// No time limit may hide that the screen did not come back.
func TestLimitsKeepALostScreen(t *testing.T) {
	client := fakeClient(t, logged("00:00:00 - SDL Info (0): Compiled with SDL 2.32.4")+"exec sleep 30\n", func(run func() error) error {
		return errors.Join(run(), display.ErrRestore)
	})
	client.startLimit = 300 * time.Millisecond
	if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{}); !errors.Is(err, display.ErrRestore) {
		t.Error("late:", err)
	}
	client = fakeClient(t, logged("Failed to connect to wolf.example")+"exec sleep 30\n", func(run func() error) error {
		return errors.Join(run(), display.ErrRestore)
	})
	client.failedLimit = 100 * time.Millisecond
	if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{}); !errors.Is(err, display.ErrRestore) {
		t.Error("failed:", err)
	}
}

// A list that is cancelled needs a moment to end. The app waits for that.
func TestSettleWaitsForTheList(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "began")
	gone := marker + "-gone"
	client := fakeClient(t, "trap 'sleep .5; echo > "+gone+"; exit' TERM\necho > "+marker+"\nwhile :; do sleep .05; done\n", nilHandoff)
	ctx, cancel := context.WithCancel(t.Context())
	go client.Apps(ctx)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(marker); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatal("no list")
		}
	}
	cancel()
	client.Settle(t.Context())
	if _, err := os.Stat(gone); err != nil {
		t.Error("the list still runs")
	}
	(*Client)(nil).Settle(t.Context())
}

func TestHostHasALimit(t *testing.T) {
	for _, tc := range []struct {
		host string
		ok   bool
	}{{"wolf.example", true}, {"[fe80::1%eth0]:47989", true}, {strings.Repeat("a", 253) + ":65535", true}, {strings.Repeat("a", 260), false}} {
		if _, err := New(Options{Host: tc.host}); (err == nil) != tc.ok {
			t.Errorf("%d letters: %v", len(tc.host), err)
		}
	}
}

// Back must know of the picture before the end of that line is written, and it
// must not trust a log that says nothing.
func TestBackIsOffWhenAPictureMayBeThere(t *testing.T) {
	covered := 0
	d := diagnosis{covered: func() { covered++ }}
	for _, part := range []string{"00:00:00 - SDL Info (0): Compiled ", "with SDL 2.32.4"} {
		d.Write([]byte(part))
	}
	if !d.reads.Load() || d.streams.Load() {
		t.Error("the first line without its end")
	}
	d.Write([]byte("\n00:00:02 - SDL Info (0): Starting input stream..."))
	if !d.streams.Load() || covered > 0 {
		t.Error("the input without its end")
	}
	d.Write([]byte("\n00:00:03 - SDL Info (0): Received first video"))
	if covered > 0 {
		t.Error("half a line")
	}
	if d.Write([]byte(" packet")); covered == 0 {
		t.Error("the picture without its end")
	}

	for name, lines := range map[string][]string{"silent": nil, "speaks": {"00:00:00 - SDL Info (0): Compiled with SDL 2.32.4"}} {
		client := fakeClient(t, logged(lines...)+"exec sleep 1.5\n", nilHandoff)
		client.silentLimit = 700 * time.Millisecond
		var off atomic.Bool
		if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{Covered: func() { off.Store(true) }}); err != nil || off.Load() != (name == "silent") {
			t.Errorf("%s: Play = %v, Back off %v", name, err, off.Load())
		}
	}
}
