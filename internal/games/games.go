// Package games lists and launches Wolf apps through Moonlight Qt.
package games

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrUnavailable = errors.New("Moonlight Qt is unavailable")
	ErrNotPaired   = errors.New("Moonlight is not paired. Enter the PIN shown on the TV in Iglo-OS Gaming")
	ErrHostOffline = errors.New("cannot reach Wolf. Start gaming in Iglo-OS and check the host address")
	ErrBusy        = errors.New("Moonlight is already running")
)

const (
	listTimeout = 40 * time.Second
	pairTimeout = 3 * time.Minute
	stopTimeout = 5 * time.Second
	listLimit   = 1 << 20
)

// App identifies a title by the name that Moonlight's stream command accepts.
type App struct {
	Name string
}

// Options configures a Moonlight client. Host is the Wolf address shown in
// Iglo-OS Gaming. An empty Executable uses moonlight-qt from PATH.
// Handoff wraps graphical commands and must wait for the command to finish.
type Options struct {
	Host       string
	Executable string
	DRM        bool
	Handoff    func(func() error) error
}

// Client uses the host identity and pairing stored in the user's Moonlight
// profile. It runs one command at a time to keep display handoffs and profile
// updates from overlapping.
type Client struct {
	options Options
	busy    sync.Mutex
}

func New(options Options) (*Client, error) {
	options.Host = strings.TrimSpace(options.Host)
	if !validName(options.Host) || strings.Contains(options.Host, "://") {
		return nil, errors.New("enter the Wolf address shown in Iglo-OS Gaming")
	}
	if options.DRM && options.Handoff == nil {
		return nil, errors.New("Moonlight requires a display handoff on DRM")
	}
	if options.Executable == "" {
		options.Executable = "moonlight-qt"
	}
	return &Client{options: options}, nil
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
	return c.list(ctx)
}

func (c *Client) list(ctx context.Context) ([]App, error) {
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	platform := ""
	if c.options.DRM || runtime.GOOS == "linux" {
		platform = "offscreen"
	}
	cmd, err := c.command(ctx, platform, "list", "--", c.options.Host)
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
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrUnavailable
		}
		output := stderr.buffer.String()
		if strings.Contains(output, "Please open Moonlight to pair before retrieving games list.") {
			return nil, ErrNotPaired
		}
		if strings.Contains(output, "Failed to connect to "+c.options.Host) {
			return nil, ErrHostOffline
		}
		return nil, fmt.Errorf("Moonlight could not list games: %w", err)
	}
	if stdout.truncated {
		return nil, errors.New("Moonlight returned a game list that is too large")
	}
	return parseApps(&stdout.buffer)
}

// Pair displays a PIN for approval in the authenticated Iglo-OS Gaming page.
// Wolf facb8e0 and the Iglo-OS flow were checked on 2026-12-10 against
// docs/gaming.md and internal/agent/gamingpair.go in the Iglo-OS repository.
func (c *Client) Pair(ctx context.Context) error {
	if !c.busy.TryLock() {
		return ErrBusy
	}
	defer c.busy.Unlock()

	pairCtx, cancel := context.WithTimeout(ctx, pairTimeout)
	defer cancel()
	if err := c.runGraphical(pairCtx, "pair", "--", c.options.Host); err != nil {
		return err
	}
	// The pairing window can quit with status zero on success or cancel.
	// Verify the pairing with an authenticated list after restoring the menu.
	_, err := c.list(ctx)
	return err
}

// Play gives the selected game the screen until Moonlight exits. The native
// client displays connection and stream errors on the TV.
func (c *Client) Play(ctx context.Context, app App) error {
	if !validName(app.Name) {
		return errors.New("choose a game with a valid title")
	}
	if !c.busy.TryLock() {
		return ErrBusy
	}
	defer c.busy.Unlock()

	return c.runGraphical(ctx, "stream", "--1080", "--fps", "60", "--video-codec", "HEVC", "--", c.options.Host, app.Name)
}

func (c *Client) runGraphical(ctx context.Context, args ...string) error {
	platform := ""
	if c.options.DRM {
		platform = "eglfs"
	}
	cmd, err := c.command(ctx, platform, args...)
	if err != nil {
		return err
	}
	run := func() error {
		err := cmd.Run()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, os.ErrNotExist) {
			return ErrUnavailable
		}
		if err != nil {
			return fmt.Errorf("Moonlight could not complete %s: %w", args[0], err)
		}
		return nil
	}
	if c.options.Handoff != nil {
		return c.options.Handoff(run)
	}
	return run()
}

func (c *Client) command(ctx context.Context, platform string, args ...string) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := exec.LookPath(c.options.Executable)
	if err != nil {
		return nil, ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, path, args...)
	if platform != "" {
		cmd.Env = append(cmd.Environ(), "QT_QPA_PLATFORM="+platform)
	}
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
