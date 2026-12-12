//go:build linux && (arm64 || amd64)

package input

import (
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

func TestEvdevKeys(t *testing.T) {
	device := &evdevInput{}
	for _, step := range []struct {
		code  uint16
		value int32
		want  Action
	}{
		{103, 1, Action{Kind: Up}},
		{103, 2, Action{Kind: Up, Repeat: true}},
		{103, 0, Action{}},
		{0x130, 1, Action{Kind: OK}},
		{0x130, 2, Action{}},
		{0x131, 1, Action{Kind: Back}},
		{164, 1, Action{Kind: PlayPause}},
		{164, 2, Action{}},
		{30, 1, Action{Kind: Text, Text: "a"}},
		{leftShift, 1, Action{}},
		{30, 2, Action{Kind: Text, Text: "A"}},
		{3, 1, Action{Kind: Text, Text: "@"}},
		{leftShift, 0, Action{}},
		{capsLock, 1, Action{}},
		{capsLock, 2, Action{}},
		{30, 1, Action{Kind: Text, Text: "A"}},
		{leftCtrl, 1, Action{}},
		{30, 1, Action{}},
		{maxKey + 1, 1, Action{}},
	} {
		if got := device.key(step.code, step.value); got != step.want {
			t.Errorf("key %d value %d = %+v, want %+v", step.code, step.value, got, step.want)
		}
	}
}

func TestEvdevDpad(t *testing.T) {
	device := &evdevInput{hasHat: [2]bool{true, false}}
	for _, step := range []struct {
		axis  uint16
		value int32
		want  Kind
	}{
		{hatX, -1, Left},
		{hatX, -1, ""},
		{hatX, 0, ""},
		{hatX, -1, Left},
		{hatY, 1, ""},
		{hatX, 1, Right},
		{hatX, 123, ""},
	} {
		if got := device.hat(step.axis, step.value).Kind; got != step.want {
			t.Errorf("hat %d value %d = %q, want %q", step.axis, step.value, got, step.want)
		}
	}
}

func TestEvdevReadRecoversFromDroppedEvents(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe2(fds[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])
	e := &evdevInput{fd: fds[0]}
	events := make([]byte, 0, 6*evdevEventSize)
	appendEvent := func(kind, code uint16, value int32) {
		var event [evdevEventSize]byte
		binary.NativeEndian.PutUint16(event[16:18], kind)
		binary.NativeEndian.PutUint16(event[18:20], code)
		binary.NativeEndian.PutUint32(event[20:24], uint32(value))
		events = append(events, event[:]...)
	}
	appendEvent(evKey, leftShift, 1)
	appendEvent(evSyn, synDropped, 0)
	appendEvent(evKey, 28, 1)
	appendEvent(evSyn, synReport, 0)
	appendEvent(evKey, 30, 1)
	appendEvent(evKey, 103, 1)
	if _, err := unix.Write(fds[1], events); err != nil {
		t.Fatal(err)
	}
	actions := make(chan Action, len(events))
	if err := e.read(context.Background(), actions, unix.POLLIN); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 {
		t.Fatalf("got %d actions, want two after re-sync", len(actions))
	}
	if action := <-actions; action != (Action{Kind: Text, Text: "a"}) {
		t.Errorf("first action = %+v, want lowercase a", action)
	}
	if action := <-actions; action.Kind != Up {
		t.Errorf("second action = %+v, want Up", action)
	}
}

func TestCECAddressAndKeyRepeat(t *testing.T) {
	c := &cecInput{state: CECState{PhysicalAddress: 0x2100, LogicalMask: 1 << 4}}
	const start = uint64(time.Second)
	for _, step := range []struct {
		payload []byte
		offset  time.Duration
		want    Kind
	}{
		{[]byte{0x08, cecKeyPressed, 0x01}, 0, ""},
		{[]byte{0x0f, cecKeyPressed, 0x01}, 0, ""},
		{[]byte{0x04, cecKeyPressed}, 0, ""},
		{[]byte{0x04, cecKeyPressed, 0x01}, 0, Up},
		{[]byte{0x04, cecKeyPressed, 0x01}, 200 * time.Millisecond, ""},
		{[]byte{0x04, cecKeyPressed, 0x01}, 320 * time.Millisecond, Up},
		{[]byte{0x04, cecKeyPressed, 0x01}, 420 * time.Millisecond, ""},
		{[]byte{0x04, cecKeyPressed, 0x01}, 450 * time.Millisecond, Up},
		{[]byte{0x04, cecKeyReleased}, 500 * time.Millisecond, ""},
		{[]byte{0x04, cecKeyPressed, 0x00}, 520 * time.Millisecond, OK},
		{[]byte{0x04, cecKeyPressed, 0x00}, 900 * time.Millisecond, ""},
		{[]byte{0x04, cecKeyPressed, 0x00}, 2 * time.Second, OK},
		{[]byte{0x04, cecKeyPressed, 0x0d}, 2 * time.Second, Back},
	} {
		stepAction := c.message(step.payload, start+uint64(step.offset))
		wantRepeat := step.offset == 320*time.Millisecond || step.offset == 450*time.Millisecond
		if stepAction.Kind != step.want || stepAction.Repeat != wantRepeat {
			t.Errorf("message % x at %s = %+v, want %q with repeat %t", step.payload, step.offset, stepAction, step.want, wantRepeat)
		}
	}
}

func TestRunLinuxMissingDeviceAndCancel(t *testing.T) {
	const wait = time.Second
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	reported := make(chan error, 1)
	done := make(chan error, 1)
	path := t.TempDir() + "/cec0"
	go func() {
		done <- RunLinux(ctx, LinuxConfig{
			CECDevice: path, DisableEvdev: true,
			OnError: func(err error) { reported <- err },
		}, nil)
	}()
	select {
	case err := <-reported:
		if !errors.Is(err, unix.ENOENT) || !strings.Contains(err.Error(), "cec0") {
			t.Fatalf("missing device reported as %v", err)
		}
	case <-time.After(wait):
		t.Fatal("missing CEC device was not reported")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cancel returned %v", err)
		}
	case <-time.After(wait):
		t.Fatal("reader did not stop on cancellation")
	}
}

func TestCECIOCTLABI(t *testing.T) {
	for _, ioctl := range []struct {
		dir, nr, size, want uintptr
	}{
		{iocRead | iocWrite, 0, unsafe.Sizeof(cecCaps{}), 0xc04c6100},
		{iocRead, 3, unsafe.Sizeof(cecLogAddrs{}), 0x805c6103},
		{iocRead | iocWrite, 4, unsafe.Sizeof(cecLogAddrs{}), 0xc05c6104},
		{iocRead | iocWrite, 6, unsafe.Sizeof(cecMessage{}), 0xc0386106},
		{iocRead | iocWrite, 7, unsafe.Sizeof(cecEvent{}), 0xc0506107},
		{iocWrite, 9, unsafe.Sizeof(uint32(0)), 0x40046109},
	} {
		if got := ioctlNumber(ioctl.dir, cecAdapter, ioctl.nr, ioctl.size); got != ioctl.want {
			t.Errorf("ioctl %d = %#x, want %#x", ioctl.nr, got, ioctl.want)
		}
	}
}

func TestWheelPrefersHighResolutionEvents(t *testing.T) {
	e := evdevInput{highResWheel: true}
	for _, event := range []struct {
		code  uint16
		value int32
		want  Action
	}{
		{relWheelHiRes, -60, Action{}},
		{relWheelHiRes, -60, Action{Kind: Scroll, ScrollY: 1}},
		{relWheel, -1, Action{}},
		{relWheelHiRes, 240, Action{Kind: Scroll, ScrollY: -2}},
	} {
		if got := e.wheel(event.code, event.value); got != event.want {
			t.Fatalf("wheel event %d %d = %+v, want %+v", event.code, event.value, got, event.want)
		}
	}
	e.highResWheel = false
	if got := e.wheel(relWheel, 1); got != (Action{Kind: Scroll, ScrollY: -1}) {
		t.Fatalf("ordinary wheel = %+v", got)
	}
}

func TestCECPageControlsScroll(t *testing.T) {
	c := cecInput{state: CECState{LogicalMask: 1 << 4}}
	for code, steps := range map[byte]int{cecPageUp: -1, cecPageDown: 1} {
		if got := c.message([]byte{0x04, cecKeyPressed, code}, 0); got != (Action{Kind: Scroll, ScrollY: steps}) {
			t.Fatalf("CEC page code %x = %+v", code, got)
		}
	}
}
