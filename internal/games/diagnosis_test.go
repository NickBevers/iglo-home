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
		"lost after video":     {[]string{video, lost, quit}, 0, nil},
		"unknown":              {[]string{"Something new went wrong"}, 0, nil},
		"nothing":              {nil, 0, nil},
		"a failure, then fine": {[]string{"Failed to connect to a service", video, quit}, 0, nil},
		"search for hosts":     {[]string{"Request failed: 404 Not found"}, 0, nil},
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

func TestPairTellsWhatWentWrong(t *testing.T) {
	unpaired := "if [ \"$1\" = list ]; then printf 'Please open Moonlight to pair before retrieving games list.\\n' >&2; exit 255; fi\n"
	for name, tc := range map[string]struct {
		script string
		want   error
	}{
		"wrong PIN":  {unpaired + logged("Pairing with server generation: 7", "Incorrect PIN"), ErrPairRefused},
		"refused":    {unpaired + logged("Failed pairing at stage #1"), ErrPairRefused},
		"in use":     {unpaired + logged("Server likely already pairing"), ErrPairRefused},
		"no host":    {unpaired + logged("Failed to connect to wolf.example"), ErrHostOffline},
		"no answer":  {unpaired + logged("Pairing with server generation: 7") + "exec sleep 30\n", ErrPINExpired},
		"closed":     {unpaired + logged("Pairing with server generation: 7"), ErrNotPaired},
		"known host": {"if [ \"$1\" = list ]; then echo Steam; fi\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			client := fakeClient(t, tc.script, nilHandoff)
			client.pairLimit = 5 * time.Second
			if tc.want == ErrPINExpired {
				client.pairLimit = 300 * time.Millisecond
			}
			err := client.Pair(t.Context(), WolfHost)
			if err == nil {
				_, err = client.Paired(t.Context(), WolfHost)
			}
			if !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
				t.Fatalf("Pair = %v. Want %v", err, tc.want)
			}
		})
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

// No time limit may hide that the screen did not come back.
func TestLimitsKeepALostScreen(t *testing.T) {
	client := fakeClient(t, logged("00:00:00 - SDL Info (0): Compiled with SDL 2.32.4")+"exec sleep 30\n", func(run func() error) error {
		return errors.Join(run(), display.ErrRestore)
	})
	client.startLimit, client.pairLimit = 300*time.Millisecond, 300*time.Millisecond
	if err := client.Pair(t.Context(), WolfHost); !errors.Is(err, display.ErrRestore) {
		t.Error("pair:", err)
	}
	if err := client.Play(t.Context(), App{Name: "Garden"}, display.Picture{}); !errors.Is(err, display.ErrRestore) {
		t.Error("stream:", err)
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
