package games

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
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
