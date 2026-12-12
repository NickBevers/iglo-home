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

	var paths []string
	var fds []unix.PollFd
	var nextScan time.Time
	for ctx.Err() == nil {
		if !time.Now().Before(nextScan) {
			scanDevices(cfg, devices, lastError, report)
			nextScan = time.Now().Add(rediscoveryInterval)
		}
		paths = paths[:0]
		fds = append(fds[:0], unix.PollFd{Fd: int32(wake), Events: unix.POLLIN})
		for path, d := range devices {
			paths = append(paths, path)
			fds = append(fds, unix.PollFd{Fd: int32(d.fd), Events: d.events})
		}
		timeout := max(0, (time.Until(nextScan) + time.Millisecond - 1).Milliseconds())
		if _, err := unix.Poll(fds, int(timeout)); err != nil {
			if err == unix.EINTR {
				continue
			}
			return fmt.Errorf("poll input devices: %w", err)
		}
		if fds[0].Revents != 0 || ctx.Err() != nil {
			return nil
		}
		for i, path := range paths {
			revents := fds[i+1].Revents
			if revents == 0 {
				continue
			}
			d := devices[path]
			var err error
			if revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
				err = unix.ENODEV
			} else {
				err = d.receive(ctx, actions, revents)
			}
			if err != nil {
				report(path, err)
				_ = unix.Close(d.fd)
				delete(devices, path)
			}
		}
	}
	return nil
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
	case actions <- action:
	case <-ctx.Done():
	}
}

func repeatable(kind Kind) bool {
	switch kind {
	case Up, Down, Left, Right, Text, Scroll:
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
