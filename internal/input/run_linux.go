//go:build linux && (arm64 || amd64)

package input

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const rediscoveryInterval = 2 * time.Second

type device struct {
	fd      int
	events  int16
	receive func(context.Context, chan<- Action, int16) error
	// A key can also say something by staying down. These are nil without one.
	due  func() time.Time
	held func(now time.Time, quiet bool) Action
}

// RunLinux reads Linux input until ctx is canceled. Missing devices and
// device errors are retried, and the caller retains ownership of actions.
func RunLinux(ctx context.Context, cfg LinuxConfig, actions chan<- Action) error {
	if cfg.DisableEvdev && cfg.DisableCEC {
		<-ctx.Done()
		return nil
	}
	if cfg.CECDevice == "" {
		cfg.CECDevice = "/dev/cec0"
	}

	wake, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		return fmt.Errorf("create input wake descriptor: %w", err)
	}
	woken := make(chan struct{})
	stopWake := context.AfterFunc(ctx, func() {
		defer close(woken)
		var data [8]byte
		binary.NativeEndian.PutUint64(data[:], 1)
		for {
			if _, err := unix.Write(wake, data[:]); err != unix.EINTR {
				return
			}
		}
	})
	defer func() {
		if !stopWake() {
			<-woken
		}
		_ = unix.Close(wake)
	}()

	devices := make(map[string]*device)
	defer func() {
		for _, d := range devices {
			_ = unix.Close(d.fd)
		}
	}()

	lastError := make(map[string]string)
	report := func(path string, err error) {
		if cfg.OnError == nil || lastError[path] == err.Error() {
			return
		}
		lastError[path] = err.Error()
		cfg.OnError(fmt.Errorf("input %s: %w", path, err))
	}

	var nextScan time.Time
	for ctx.Err() == nil {
		if !time.Now().Before(nextScan) {
			scanDevices(cfg, devices, lastError, report)
			nextScan = time.Now().Add(rediscoveryInterval)
		}
		if done, err := readDevices(ctx, wake, devices, nextScan, actions, report); done || err != nil {
			return err
		}
	}
	return nil
}

// readDevices waits for input until then, and reads it.
func readDevices(ctx context.Context, wake int, devices map[string]*device, until time.Time, actions chan<- Action, report func(string, error)) (done bool, err error) {
	paths := make([]string, 0, len(devices))
	fds := append(make([]unix.PollFd, 0, len(devices)+1), unix.PollFd{Fd: int32(wake), Events: unix.POLLIN})
	for path, d := range devices {
		paths = append(paths, path)
		fds = append(fds, unix.PollFd{Fd: int32(d.fd), Events: d.events})
		if d.due != nil {
			if due := d.due(); !due.IsZero() && due.Before(until) {
				until = due
			}
		}
	}
	timeout := max(0, (time.Until(until) + time.Millisecond - 1).Milliseconds())
	if _, err := unix.Poll(fds, int(timeout)); err != nil {
		if err == unix.EINTR {
			return false, nil
		}
		return false, fmt.Errorf("poll input devices: %w", err)
	}
	if fds[0].Revents != 0 || ctx.Err() != nil {
		return true, nil
	}
	read := func(path string, revents int16) {
		if revents == 0 {
			return
		}
		d, err := devices[path], error(unix.ENODEV)
		if revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) == 0 {
			err = d.receive(ctx, actions, revents)
		}
		if err != nil {
			report(path, err)
			_ = unix.Close(d.fd)
			delete(devices, path)
		}
	}
	for i, path := range paths {
		read(path, fds[i+1].Revents)
	}
	// The other devices took time. A release or an unplug that came in the
	// meantime wins from a key that was held.
	for path, d := range devices {
		if d.held == nil || d.due().IsZero() || time.Now().Before(d.due()) {
			continue
		}
		again := []unix.PollFd{{Fd: int32(d.fd), Events: d.events}}
		if _, err := unix.Poll(again, 0); err != nil {
			continue
		}
		read(path, again[0].Revents)
		if devices[path] != nil && ctx.Err() == nil {
			sendAction(ctx, actions, d.held(time.Now(), again[0].Revents == 0))
		}
	}
	return false, nil
}

func scanDevices(cfg LinuxConfig, devices map[string]*device, lastError map[string]string, report func(string, error)) {
	paths := cfg.EvdevPaths
	explicit := len(paths) != 0
	if cfg.DisableEvdev {
		paths = nil
	} else if !explicit {
		paths, _ = filepath.Glob("/dev/input/event*")
	}

	wanted := make(map[string]bool, len(paths)+1)
	for _, path := range paths {
		wanted[path] = false
	}
	if !cfg.DisableCEC {
		wanted[cfg.CECDevice] = true
	}
	for path := range lastError {
		if _, ok := wanted[path]; !ok {
			delete(lastError, path)
		}
	}
	for path, d := range devices {
		if _, ok := wanted[path]; !ok || !sameDevice(d.fd, path) {
			_ = unix.Close(d.fd)
			delete(devices, path)
		}
	}
	for path, cec := range wanted {
		if _, ok := devices[path]; ok {
			continue
		}
		var d *device
		var err error
		if cec {
			d, err = openCEC(path, cfg)
		} else {
			d, err = openEvdev(path, !cfg.DisableCEC)
		}
		if err != nil {
			if cec || explicit || (!errors.Is(err, errNotInput) && !errors.Is(err, unix.ENOENT)) {
				report(path, err)
			}
			continue
		}
		delete(lastError, path)
		devices[path] = d
	}
}

func sameDevice(fd int, path string) bool {
	var open, named unix.Stat_t
	return unix.Fstat(fd, &open) == nil && unix.Stat(path, &named) == nil && open.Dev == named.Dev && open.Ino == named.Ino
}

func sendAction(ctx context.Context, actions chan<- Action, action Action) {
	if action.Kind == "" || actions == nil {
		return
	}
	select {
	case actions <- action.Now():
	case <-ctx.Done():
	}
}

func repeatable(kind Kind) bool {
	switch kind {
	case Up, Down, Left, Right, Text:
		return true
	}
	return false
}

// The ioctl encoding below is from asm-generic/ioctl.h in Raspberry Pi OS
// Linux 6.18.65-1+rpt1, checked 2026-12-10. Both arm64 and amd64 use it.
const (
	iocRead  = 2
	iocWrite = 1
)

func ioctlNumber(direction, group, nr, size uintptr) uintptr {
	return direction<<30 | size<<16 | group<<8 | nr
}

func ioctl(fd int, request uintptr, argument unsafe.Pointer) error {
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(argument))
	runtime.KeepAlive(argument)
	if errno != 0 {
		return errno
	}
	return nil
}
