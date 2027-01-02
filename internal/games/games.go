// Package games lists and launches Wolf apps through Moonlight Qt.
package games

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/NickBevers/iglo-home/internal/display"
)

var (
	ErrUnavailable = errors.New("Moonlight Qt is unavailable")
	ErrNotPaired   = errors.New("Moonlight is not paired. Enter the PIN shown on the TV in Iglo-OS Gaming")
	ErrHostOffline = errors.New("cannot reach Wolf. Start gaming in Iglo-OS and check the host address")
	ErrBusy        = errors.New("Moonlight is already running")
)

const (
	listTimeout = 40 * time.Second
	stopTimeout = 5 * time.Second
	// The first start of an app can take a while. A question of Moonlight, such as
	// about another app that is open, would wait for ever.
	startTimeout = 90 * time.Second
	// Moonlight writes its first line before it does anything else.
	silentTimeout = 5 * time.Second
	// Moonlight waits for an OK when a stream has failed. Its last lines come first.
	failedTimeout = 2 * time.Second
	listLimit     = 1 << 20
)

// App identifies a title by the name that Moonlight's stream command accepts.
type App struct {
	Name string
}

// Options configures a Moonlight client. Host enables the Wolf apps menu.
// Prepared catalog games use DirectHost when set and Host otherwise.
// An empty Executable uses moonlight-qt from PATH.
// Handoff wraps graphical commands and waits for them to finish.
// StreamHandoff keeps a picture of the page on screen until the stream draws.
type Options struct {
	Host          string
	DirectHost    string
	Executable    string
	DRM           bool
	Handoff       func(func() error) error
	StreamHandoff func(picture display.Picture, run func() error) error
}

// Client uses the host identity and pairing stored in the user's Moonlight
// profile. It runs one command at a time to keep display handoffs and profile
// updates from overlapping.
type Client struct {
	options Options
	busy    turn

	limits
}

// limits are fields so that tests can shorten them.
type limits struct {
	listLimit, startLimit, silentLimit, failedLimit time.Duration

	pairLimit, seekLimit, knownLimit, saveLimit, staleLimit time.Duration // see Pair
}

// turn is held by the one Moonlight command that runs.
type turn chan struct{}

func (t turn) TryLock() bool {
	select {
	case t <- struct{}{}:
		return true
	default:
		return false
	}
}

func (t turn) Unlock() { <-t }

// Settle waits until no Moonlight command runs. A cancelled one still needs a
// moment to end.
func (c *Client) Settle(ctx context.Context) {
	if c == nil {
		return
	}
	select {
	case c.busy <- struct{}{}:
		c.busy.Unlock()
	case <-ctx.Done():
	}
}

// maxHost is a DNS name with a port.
const maxHost = 253 + len(":65535")

func New(options Options) (*Client, error) {
	options.Host = strings.TrimSpace(options.Host)
	if options.Host != "" || options.DirectHost == "" {
		if !validName(options.Host) || len(options.Host) > maxHost || strings.Contains(options.Host, "://") {
			return nil, errors.New("enter the Wolf address shown in Iglo-OS Gaming")
		}
	}
	if options.DirectHost == "" {
		options.DirectHost = options.Host
	} else if !validDirectHost(options.DirectHost) {
		return nil, errors.New("games.direct_host needs a hostname or IP address with an optional port")
	}
	if options.DRM && options.Handoff == nil {
		return nil, errors.New("Moonlight requires a display handoff on DRM")
	}
	if options.Executable == "" {
		options.Executable = "moonlight-qt"
	}
	return &Client{options: options, busy: make(turn, 1), limits: limits{
		listLimit: listTimeout, startLimit: startTimeout, silentLimit: silentTimeout, failedLimit: failedTimeout,
		pairLimit: pairTimeout, seekLimit: seekTimeout, knownLimit: knownTimeout, saveLimit: saveTimeout, staleLimit: staleTimeout,
	}}, nil
}

// HasWolfApps reports whether the TV has a separate Wolf apps menu.
func (c *Client) HasWolfApps() bool {
	return c != nil && c.options.Host != ""
}

// Moonlight Qt v6.2.0 matches a bare IP on any port. Use explicit ports for
// two hosts on the same machine. Checked app/backend/computerseeker.cpp and
// app/backend/nvaddress.cpp on 2026-12-21.
func validDirectHost(address string) bool {
	if addr, err := netip.ParseAddr(address); err == nil {
		return addr.Zone() == ""
	}
	if addr, err := netip.ParseAddrPort(address); err == nil {
		return addr.Addr().Zone() == "" && addr.Port() > 0
	}
	host, port, hasPort := strings.Cut(address, ":")
	if hasPort {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return false
		}
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return len(host) <= 253
}

// Moonlight Qt v6.2.0 from the Raspberry Pi OS Trixie vendor repository.
// Verified 2026-12-10 against app/cli/commandlineparser.cpp, app/cli/listapps.cpp,
// app/gui/CliPair.qml, app/gui/CliStartStreamSegue.qml and app/main.cpp in
// https://github.com/moonlight-stream/moonlight-qt/tree/v6.2.0.
// The list command fetches the latest app list over the paired connection.
func (c *Client) Apps(ctx context.Context) ([]App, error) {
	if !c.busy.TryLock() {
		return nil, ErrBusy
	}
	defer c.busy.Unlock()
	return c.list(ctx, c.options.Host)
}

func (c *Client) list(parent context.Context, host string) ([]App, error) {
	ctx, cancel := context.WithTimeout(parent, c.listLimit)
	defer cancel()

	cmd, err := c.command(ctx, "list", "--", host)
	if err != nil {
		return nil, err
	}
	// Use English for the pairing diagnostic when Moonlight uses the system
	// language. A language chosen in Moonlight may override this.
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	stdout := limitedOutput{limit: listLimit}
	stderr := limitedOutput{limit: 16 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if parent.Err() != nil {
			return nil, parent.Err()
		}
		if ctx.Err() != nil {
			return nil, ErrListLate
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrUnavailable
		}
		output := stderr.buffer.String()
		if strings.Contains(output, "Please open Moonlight to pair before retrieving games list.") {
			return nil, ErrNotPaired
		}
		if strings.Contains(output, "Failed to connect to "+host) {
			return nil, ErrHostOffline
		}
		return nil, fmt.Errorf("%w: %w", ErrListUnread, err)
	}
	if stdout.truncated {
		return nil, ErrListUnread
	}
	return parseApps(&stdout.buffer)
}

// Host says which of the two hosts a pairing is for.
type Host int

const (
	WolfHost Host = iota // has the Wolf apps
	GameHost             // streams the games of the catalog, and can be the same one
)

func (c *Client) address(host Host) string {
	if host == GameHost {
		return c.options.DirectHost
	}
	return c.options.Host
}

// OneHost reports whether games stream from the host of the Wolf apps.
func (c *Client) OneHost() bool { return c.options.Host == c.options.DirectHost }

// Paired asks a host for its apps, which it only gives to a paired TV.
func (c *Client) Paired(ctx context.Context, host Host) ([]App, error) {
	if !c.busy.TryLock() {
		return nil, ErrBusy
	}
	defer c.busy.Unlock()
	return c.list(ctx, c.address(host))
}

// Play gives the selected game the screen until Moonlight exits.
func (c *Client) Play(ctx context.Context, app App, picture display.Picture) error {
	return c.stream(ctx, c.options.Host, app, picture)
}

// PlayGame is Play for a game that the catalog has prepared.
func (c *Client) PlayGame(ctx context.Context, app App, picture display.Picture) error {
	return c.stream(ctx, c.options.DirectHost, app, picture)
}

func (c *Client) stream(ctx context.Context, host string, app App, picture display.Picture) error {
	if !validName(app.Name) {
		return errors.New("choose a game with a valid title")
	}
	if !c.busy.TryLock() {
		return ErrBusy
	}
	defer c.busy.Unlock()

	taken := make(chan struct{})
	picture.Taken = taken
	handoff := c.options.Handoff
	if c.options.StreamHandoff != nil {
		handoff = func(run func() error) error {
			return c.options.StreamHandoff(picture, run)
		}
	}
	session, stop := context.WithCancel(ctx)
	defer stop()
	log := diagnosis{host: host, covered: picture.Covered, taken: sync.OnceFunc(func() { close(taken) })}
	var late, failed atomic.Bool
	if c.options.DRM {
		// Its window with the reason is nowhere to be seen, so nobody closes it.
		var end *time.Timer
		log.failed = func() {
			if end == nil {
				end = time.AfterFunc(c.failedLimit, func() { failed.Store(true); stop() })
			}
		}
		log.covered = func() {
			if end != nil && end.Stop() {
				end = nil // it was not so bad
			}
			if picture.Covered != nil {
				picture.Covered()
			}
		}
	}
	limit := time.AfterFunc(c.startLimit, func() {
		if log.reads.Load() && !log.streams.Load() {
			late.Store(true)
			stop()
		} else if picture.Covered != nil {
			picture.Covered() // nobody knows how far it is, so it may be on screen
		}
	})
	defer limit.Stop()
	give := handoff
	handoff = func(run func() error) error {
		timed := func() error {
			// Without its first line nobody can tell when the picture comes, and
			// then Back must not end a game. Home still does.
			silent := time.AfterFunc(c.silentLimit, func() {
				if !log.reads.Load() && picture.Covered != nil {
					picture.Covered()
				}
			})
			defer silent.Stop()
			return run()
		}
		if give == nil {
			return timed()
		}
		return give(timed)
	}
	err := c.runLogged(session, handoff, &log, "stream", "--1080", "--fps", "60", "--video-codec", "HEVC", "--", host, app.Name)
	switch {
	case ctx.Err() != nil:
	case failed.Load():
		return display.Instead(err, log.reason())
	case late.Load():
		return display.Instead(err, ErrNoPicture)
	}
	return err
}

func (c *Client) runLogged(ctx context.Context, handoff func(func() error) error, log *diagnosis, args ...string) error {
	cmd, err := c.command(ctx, args...)
	if err != nil {
		return err
	}
	// The English texts and no others tell how it went. A language chosen in
	// Moonlight may override this, and then a failure stays silent.
	cmd.Env = append(cmd.Environ(), "LC_ALL=C.UTF-8")
	cmd.Stderr = log
	run := func() error {
		err := cmd.Run()
		log.close()
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, os.ErrNotExist):
			return ErrUnavailable
		case log.reason() != nil:
			return log.reason()
		case err == nil || log.ended || errors.Is(err, exec.ErrWaitDelay):
			return nil
		}
		return fmt.Errorf("%w: %w", ErrStreamStopped, err)
	}
	if handoff != nil {
		return handoff(run)
	}
	return run()
}

// platform says where a command of Moonlight draws. Its own window is never on
// the TV. Only the stream is, which SDL draws.
//
// Checked on 2026-12-31 against app/main.cpp of Moonlight Qt v6.2.0, which
// takes over the SDL driver for a few platforms of Qt and not for offscreen,
// and on the TV with Raspberry Pi OS Trixie. SDL there writes "Could not
// restore CRTC" after a good stream.
func (c *Client) platform(command string) []string {
	unseen := []string{"QT_QPA_PLATFORM=offscreen", "QT_QPA_OFFSCREEN_NO_GLX=1", "QT_QUICK_BACKEND=software"}
	switch {
	case command == "stream" && c.options.DRM:
		return append(unseen, "SDL_VIDEODRIVER=kmsdrm")
	case command == "stream", !c.options.DRM && runtime.GOOS != "linux":
		return nil // in a window, for development
	case command == "list":
		return unseen[:1] // it draws nothing
	}
	return append(unseen, "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
}

func (c *Client) command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := exec.LookPath(c.options.Executable)
	if err != nil {
		return nil, ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(cmd.Environ(), c.platform(args[0])...)
	// SIGTERM asks Moonlight to stop its stream and quit. Bound the wait
	// before taking the display back if the client hangs.
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	}
	cmd.WaitDelay = stopTimeout
	return cmd, nil
}

func parseApps(output *bytes.Buffer) ([]App, error) {
	// Moonlight prints one name per line. Its CSV mode doesn't escape quotes.
	scanner := bufio.NewScanner(output)
	var apps []App
	seen := make(map[string]bool)
	for scanner.Scan() {
		name := scanner.Text()
		if validName(name) && !seen[name] {
			apps = append(apps, App{Name: name})
			seen[name] = true
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read Moonlight game list: %w", err)
	}
	return apps, nil
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) == -1
}

type limitedOutput struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	size := min(len(p), o.limit-o.buffer.Len())
	o.buffer.Write(p[:size])
	o.truncated = o.truncated || size != len(p)
	return len(p), nil
}
