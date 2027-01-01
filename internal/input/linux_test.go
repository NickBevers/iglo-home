//go:build linux && (arm64 || amd64)

package input

import (
	"context"
	"encoding/binary"
	"errors"
	"slices"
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
		{0x13c, 1, Action{Kind: Home, Source: ControllerMode}},
		{172, 1, Action{Kind: Home, Source: LinuxKey}},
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
	if action := <-actions; action.At.IsZero() || action != (Action{Kind: Text, Text: "a", At: action.At}) {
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
		want    Action
	}{
		{[]byte{0x08, cecKeyPressed, 0x01}, 0, Action{}},
		{[]byte{0x0f, cecKeyPressed, 0x01}, 0, Action{}},
		{[]byte{0x04, cecKeyPressed}, 0, Action{}},
		{[]byte{0x04, cecKeyPressed, 0x01}, 0, Action{Kind: Up}},
		{[]byte{0x04, cecKeyPressed, 0x01}, 55 * time.Millisecond, Action{Kind: Up, Repeat: true}},
		{[]byte{0x04, cecKeyPressed, 0x01}, 110 * time.Millisecond, Action{Kind: Up, Repeat: true}},
		{[]byte{0x04, cecKeyPressed, 0x01}, 165 * time.Millisecond, Action{Kind: Up, Repeat: true}},
		{[]byte{0x04, cecKeyReleased}, 210 * time.Millisecond, Action{}},
		{[]byte{0x04, cecKeyPressed, 0x01}, 265 * time.Millisecond, Action{Kind: Up}},
		{[]byte{0x04, cecKeyPressed, 0x02}, 320 * time.Millisecond, Action{Kind: Down}},
		{[]byte{0x04, cecKeyPressed, 0x00}, 375 * time.Millisecond, Action{Kind: OK}},
		{[]byte{0x04, cecKeyPressed, 0x00}, 430 * time.Millisecond, Action{}},
		{[]byte{0x04, cecKeyPressed, 0x00}, 2 * time.Second, Action{Kind: OK}},
		{[]byte{0x04, cecKeyPressed, 0x0d}, 2 * time.Second, Action{Kind: Back, Source: CEC}},
		// A held key goes on for as long as it is down, and counts once.
		{[]byte{0x04, cecKeyPressed, 0x0d}, 2450 * time.Millisecond, Action{}},
		{[]byte{0x04, cecKeyPressed, 0x0d}, 2900 * time.Millisecond, Action{}},
		{[]byte{0x04, cecKeyPressed, 0x09}, 3 * time.Second, Action{Kind: Home, Source: CEC}},
	} {
		got := c.message(step.payload, start+uint64(step.offset))
		if got != step.want {
			t.Errorf("message % x at %s = %+v, want %+v", step.payload, step.offset, got, step.want)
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

func TestCECAcceleratesOnlySustainedVerticalHolds(t *testing.T) {
	c := &cecInput{state: CECState{LogicalMask: 1 << 4}}
	const start = uint64(time.Second)
	for _, test := range []struct {
		at    time.Duration
		frame []byte
		want  Action
	}{
		{0, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down}},
		{480 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down, Repeat: true}},
		{600 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down, Repeat: true, VerticalSteps: 2}},
		{1100 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down, Repeat: true, VerticalSteps: 2}},
		{1220 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down, Repeat: true, VerticalSteps: 3}},
		{1250 * time.Millisecond, []byte{0x04, cecKeyReleased}, Action{}},
		{1300 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x02}, Action{Kind: Down}},
		{1400 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x01}, Action{Kind: Up}},
		{1900 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x01}, Action{Kind: Up, Repeat: true}},
		{2000 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x01}, Action{Kind: Up, Repeat: true, VerticalSteps: 2}},
		{2700 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x01}, Action{Kind: Up}},
		{2800 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x03}, Action{Kind: Left}},
		{3300 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x03}, Action{Kind: Left, Repeat: true, PossibleTap: true}},
		{3400 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x03}, Action{Kind: Left, Repeat: true, PossibleTap: true}},
		{3455 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x04}, Action{Kind: Right}},
		{3510 * time.Millisecond, []byte{0x04, cecKeyPressed, 0x04}, Action{Kind: Right, Repeat: true, PossibleTap: true}},
	} {
		if got := c.message(test.frame, start+uint64(test.at)); got != test.want {
			t.Errorf("at %s, got %+v, want %+v", test.at, got, test.want)
		}
	}
}

// pad is a controller behind a pipe.
type pad struct {
	t    *testing.T
	in   int // -1 once unplugged
	evt  *evdevInput
	last time.Time // of any action
}

// pads gives controllers and a function that reads them once, as RunLinux does.
func pads(t *testing.T, names ...string) (map[string]*pad, map[string]*device, func(time.Duration) []Action) {
	t.Helper()
	wake, err := unix.Eventfd(0, unix.EFD_NONBLOCK|unix.EFD_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(wake) })
	all, devices := map[string]*pad{}, map[string]*device{}
	for _, name := range names {
		var fds [2]int
		if err := unix.Pipe2(fds[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
			t.Fatal(err)
		}
		e := &evdevInput{fd: fds[0]}
		all[name], devices[name] = &pad{t: t, in: fds[1], evt: e}, e.device()
		t.Cleanup(all[name].unplug)
	}
	t.Cleanup(func() {
		for _, d := range devices { // readDevices closes the ones it drops
			_ = unix.Close(d.fd)
		}
	})
	return all, devices, func(wait time.Duration) []Action {
		t.Helper()
		actions := make(chan Action, 100)
		for until := time.Now().Add(wait); ; {
			if _, err := readDevices(t.Context(), wake, devices, until, actions, func(string, error) {}); err != nil {
				t.Fatal(err)
			}
			if !time.Now().Before(until) {
				break
			}
		}
		close(actions)
		var got []Action
		for action := range actions {
			for _, p := range all {
				p.last = action.At
			}
			action.At = time.Time{}
			got = append(got, action)
		}
		return got
	}
}

func (p *pad) send(events ...[3]int) {
	p.t.Helper()
	var data []byte
	for _, one := range events {
		var event [evdevEventSize]byte
		binary.NativeEndian.PutUint16(event[16:18], uint16(one[0]))
		binary.NativeEndian.PutUint16(event[18:20], uint16(one[1]))
		binary.NativeEndian.PutUint32(event[20:24], uint32(one[2]))
		data = append(data, event[:]...)
	}
	if _, err := unix.Write(p.in, data); err != nil {
		p.t.Fatal(err)
	}
}

// unplug closes the end of the controller once. Its number can belong to another
// file after that.
func (p *pad) unplug() {
	if p.in >= 0 {
		_ = unix.Close(p.in)
		p.in = -1
	}
}

// overdue moves the press a second back.
func (p *pad) overdue() { p.evt.home.due = p.evt.home.due.Add(-homeHoldTime) }

var (
	modeDown  = [3]int{evKey, btnMode, 1}
	modeUp    = [3]int{evKey, btnMode, 0}
	shortHome = Action{Kind: Home, Source: ControllerMode}
	heldHome  = Action{Kind: HomeHeld, Source: ControllerMode}
)

func TestHoldHomeOnAController(t *testing.T) {
	all, _, read := pads(t, "a")
	all["a"].send(modeDown)
	began := time.Now()
	if got := read(homeHoldTime - 50*time.Millisecond); !slices.Equal(got, []Action{shortHome}) {
		t.Fatalf("before the second: %v", got)
	}
	// The reader wakes up for it, long before it looks for new devices.
	got := read(homeHoldTime)
	if after := all["a"].last.Sub(began); !slices.Equal(got, []Action{heldHome}) || after < homeHoldTime || after > homeHoldTime+homeHoldTime/2 {
		t.Fatalf("after %s: %v", after, got)
	}
	if got := read(homeHoldTime + 100*time.Millisecond); len(got) != 0 {
		t.Fatalf("still down: %v", got)
	}
	all["a"].send(modeUp, modeDown, modeUp)
	if got := read(homeHoldTime + 100*time.Millisecond); !slices.Equal(got, []Action{shortHome}) {
		t.Fatalf("a short press: %v", got)
	}
}

func TestHoldHomeEnds(t *testing.T) {
	stick := [3]int{evAbs, 0, 7}
	for name, end := range map[string]func(p *pad){
		"release just in time": func(p *pad) { p.send(modeUp) },
		"release behind a full read": func(p *pad) {
			for range 32 {
				p.send(stick)
			}
			p.send(modeUp)
		},
		"unplugged":      (*pad).unplug,
		"dropped events": func(p *pad) { p.send([3]int{evSyn, synDropped, 0}, [3]int{evSyn, synReport, 0}) },
	} {
		t.Run(name, func(t *testing.T) {
			all, devices, read := pads(t, "a")
			p := all["a"]
			p.send(modeDown)
			read(10 * time.Millisecond)
			p.overdue()
			end(p)
			if got := read(50 * time.Millisecond); len(got) != 0 {
				t.Errorf("got %v", got)
			}
			if name == "unplugged" && len(devices) != 0 {
				t.Error("still reads it")
			}
		})
	}
	t.Run("a full read and nothing more", func(t *testing.T) {
		all, _, read := pads(t, "a")
		all["a"].send(modeDown)
		read(10 * time.Millisecond)
		all["a"].overdue()
		for range 32 {
			all["a"].send(stick)
		}
		if got := read(50 * time.Millisecond); !slices.Equal(got, []Action{heldHome}) {
			t.Errorf("got %v", got)
		}
	})
}

// Another device can take so long that the end of a hold is not in the answer of
// the poll before it.
func TestHoldHomeEndsBesideAnotherDevice(t *testing.T) {
	for name, tc := range map[string]struct {
		end  func(p *pad)
		want []Action
	}{
		"release":    {func(p *pad) { p.send(modeUp) }, nil},
		"unplugged":  {(*pad).unplug, nil},
		"still down": {func(*pad) {}, []Action{heldHome}},
	} {
		t.Run(name, func(t *testing.T) {
			for range 20 { // the devices have no order
				all, devices, read := pads(t, "a", "b")
				all["a"].send(modeDown)
				read(5 * time.Millisecond)
				receive := devices["b"].receive
				devices["b"].receive = func(ctx context.Context, actions chan<- Action, events int16) error {
					all["a"].overdue()
					tc.end(all["a"])
					return receive(ctx, actions, events)
				}
				all["b"].send([3]int{evAbs, 0, 7})
				if got := read(5 * time.Millisecond); !slices.Equal(got, tc.want) {
					t.Fatalf("got %v", got)
				}
			}
		})
	}
}

// After lost events a button that is down can be another press.
func TestHoldHomeAfterLostEvents(t *testing.T) {
	all, _, read := pads(t, "a")
	p := all["a"]
	p.send(modeDown)
	read(5 * time.Millisecond)
	p.send([3]int{evSyn, synDropped, 0})
	read(5 * time.Millisecond)
	if !p.evt.home.due.IsZero() {
		t.Error("still counts from the first press")
	}
	p.send([3]int{evSyn, synReport, 0}, modeDown)
	read(5 * time.Millisecond)
	p.overdue()
	if got := read(5 * time.Millisecond); !slices.Equal(got, []Action{heldHome}) {
		t.Errorf("a new press: %v", got)
	}
}

func TestHoldHomeOnTwoControllers(t *testing.T) {
	all, _, read := pads(t, "a", "b")
	all["a"].send(modeDown)
	all["b"].send(modeDown)
	if got := read(100 * time.Millisecond); !slices.Equal(got, []Action{shortHome, shortHome}) {
		t.Fatalf("pressed: %v", got)
	}
	all["b"].send(modeUp)
	if got := read(homeHoldTime); !slices.Equal(got, []Action{heldHome}) {
		t.Errorf("one is down: %v", got)
	}
}
