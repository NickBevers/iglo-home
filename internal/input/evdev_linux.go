//go:build linux && (arm64 || amd64)

package input

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Raspberry Pi OS Linux 6.18.65-1+rpt1 input.h and input-event-codes.h,
// checked 2026-12-10. The arm64 and amd64 input_event uses a 16 byte timeval.
const (
	evdevEventSize = 24
	evSyn          = 0
	evKey          = 1
	evRel          = 2
	evAbs          = 3
	synReport      = 0
	synDropped     = 3
	busCEC         = 0x1e
	hatX           = 0x10
	hatY           = 0x11
	maxKey         = 0x2ff
	maxAbs         = 0x3f
	relWheel       = 0x08
	relWheelHiRes  = 0x0b
	scrollUpKey    = 177
	scrollDownKey  = 178
	// A high resolution full detent is 120 units.
	wheelDetent = 120

	leftShift  = 42
	rightShift = 54
	capsLock   = 58
	leftCtrl   = 29
	rightCtrl  = 97
	leftAlt    = 56
	rightAlt   = 100
	leftMeta   = 125
	rightMeta  = 126
	dpadUp     = 0x220
	dpadDown   = 0x221
	dpadLeft   = 0x222
	dpadRight  = 0x223
)

var errNotInput = errors.New("device has no supported input controls")

type evdevBinding struct {
	action  Kind
	normal  rune
	shifted rune
}

// Printable keys use the physical US layout. The phone and web inputs can
// send text from the user's configured keyboard layout.
var evdevBindings = map[uint16]evdevBinding{
	1:             {action: Back}, // KEY_ESC
	14:            {action: Back}, // KEY_BACKSPACE
	28:            {action: OK},   // KEY_ENTER
	57:            {action: PlayPause},
	96:            {action: OK}, // KEY_KPENTER
	102:           {action: Home},
	103:           {action: Up},
	104:           {action: Previous}, // KEY_PAGEUP
	105:           {action: Left},
	106:           {action: Right},
	108:           {action: Down},
	109:           {action: Next}, // KEY_PAGEDOWN
	119:           {action: PlayPause},
	scrollUpKey:   {action: Scroll},
	scrollDownKey: {action: Scroll},
	127:           {action: Menu}, // KEY_COMPOSE
	128:           {action: Stop},
	139:           {action: Menu},
	158:           {action: Back},
	163:           {action: Next},
	164:           {action: PlayPause},
	165:           {action: Previous},
	166:           {action: Stop},
	172:           {action: Home},
	200:           {action: PlayPause},
	201:           {action: PlayPause},
	207:           {action: PlayPause},
	0x160:         {action: OK},
	0x130:         {action: OK},   // BTN_SOUTH
	0x131:         {action: Back}, // BTN_EAST
	0x13a:         {action: Back}, // BTN_SELECT
	0x13b:         {action: Menu}, // BTN_START
	0x13c:         {action: Home}, // BTN_MODE
	dpadUp:        {action: Up},
	dpadDown:      {action: Down},
	dpadLeft:      {action: Left},
	dpadRight:     {action: Right},

	2:  {Text, '1', '!'},
	3:  {Text, '2', '@'},
	4:  {Text, '3', '#'},
	5:  {Text, '4', '$'},
	6:  {Text, '5', '%'},
	7:  {Text, '6', '^'},
	8:  {Text, '7', '&'},
	9:  {Text, '8', '*'},
	10: {Text, '9', '('},
	11: {Text, '0', ')'},
	12: {Text, '-', '_'},
	13: {Text, '=', '+'},
	16: {Text, 'q', 'Q'},
	17: {Text, 'w', 'W'},
	18: {Text, 'e', 'E'},
	19: {Text, 'r', 'R'},
	20: {Text, 't', 'T'},
	21: {Text, 'y', 'Y'},
	22: {Text, 'u', 'U'},
	23: {Text, 'i', 'I'},
	24: {Text, 'o', 'O'},
	25: {Text, 'p', 'P'},
	26: {Text, '[', '{'},
	27: {Text, ']', '}'},
	30: {Text, 'a', 'A'},
	31: {Text, 's', 'S'},
	32: {Text, 'd', 'D'},
	33: {Text, 'f', 'F'},
	34: {Text, 'g', 'G'},
	35: {Text, 'h', 'H'},
	36: {Text, 'j', 'J'},
	37: {Text, 'k', 'K'},
	38: {Text, 'l', 'L'},
	39: {Text, ';', ':'},
	40: {Text, '\'', '"'},
	41: {Text, 0x60, '~'},
	43: {Text, '\\', '|'},
	44: {Text, 'z', 'Z'},
	45: {Text, 'x', 'X'},
	46: {Text, 'c', 'C'},
	47: {Text, 'v', 'V'},
	48: {Text, 'b', 'B'},
	49: {Text, 'n', 'N'},
	50: {Text, 'm', 'M'},
	51: {Text, ',', '<'},
	52: {Text, '.', '>'},
	53: {Text, '/', '?'},
}

type inputID struct {
	BusType, Vendor, Product, Version uint16
}

type absInfo struct {
	Value, Minimum, Maximum, Fuzz, Flat, Resolution int32
}

type evdevInput struct {
	fd             int
	keys           [maxKey/8 + 1]byte
	caps           bool
	dropped        bool
	hasHat         [2]bool
	hatValues      [2]int32
	highResWheel   bool
	wheelRemainder int
}

func openEvdev(path string, ignoreCEC bool) (_ *device, err error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = unix.Close(fd)
		}
	}()

	var id inputID
	if err := ioctl(fd, ioctlNumber(iocRead, 'E', 2, unsafe.Sizeof(id)), unsafe.Pointer(&id)); err != nil {
		return nil, err
	}
	if ignoreCEC && id.BusType == busCEC {
		return nil, errNotInput
	}

	e := &evdevInput{fd: fd}
	var keys [(maxKey + 1) / 8]byte
	if err := ioctl(fd, ioctlNumber(iocRead, 'E', 0x20+evKey, unsafe.Sizeof(keys)), unsafe.Pointer(&keys)); err != nil {
		return nil, err
	}
	var axes [(maxAbs + 1) / 8]byte
	if err := ioctl(fd, ioctlNumber(iocRead, 'E', 0x20+evAbs, unsafe.Sizeof(axes)), unsafe.Pointer(&axes)); err != nil {
		return nil, err
	}
	// Some drivers report both a D-pad button and a hat for the same press.
	e.hasHat[0] = bit(axes[:], hatX) && !bit(keys[:], dpadLeft) && !bit(keys[:], dpadRight)
	e.hasHat[1] = bit(axes[:], hatY) && !bit(keys[:], dpadUp) && !bit(keys[:], dpadDown)
	// REL_WHEEL and REL_WHEEL_HI_RES checked against Pi OS Linux 6.18.65
	// input-event-codes.h on 2026-12-12.
	var relative [2]byte
	if err := ioctl(fd, ioctlNumber(iocRead, 'E', 0x20+evRel, unsafe.Sizeof(relative)), unsafe.Pointer(&relative)); err != nil {
		return nil, err
	}
	e.highResWheel = bit(relative[:], relWheelHiRes)
	supported := e.hasHat[0] || e.hasHat[1] || e.highResWheel || bit(relative[:], relWheel)
	for code := range evdevBindings {
		if bit(keys[:], int(code)) {
			supported = true
			break
		}
	}
	if !supported {
		return nil, errNotInput
	}
	e.syncState()
	return &device{fd: fd, events: unix.POLLIN, receive: e.read}, nil
}

func (e *evdevInput) syncState() {
	clear(e.keys[:])
	e.wheelRemainder = 0
	_ = ioctl(e.fd, ioctlNumber(iocRead, 'E', 0x18, unsafe.Sizeof(e.keys)), unsafe.Pointer(&e.keys))
	var leds [2]byte
	if ioctl(e.fd, ioctlNumber(iocRead, 'E', 0x19, unsafe.Sizeof(leds)), unsafe.Pointer(&leds)) == nil {
		e.caps = bit(leds[:], 1)
	}
	for i, present := range e.hasHat {
		if !present {
			continue
		}
		var info absInfo
		if ioctl(e.fd, ioctlNumber(iocRead, 'E', 0x40+hatX+uintptr(i), unsafe.Sizeof(info)), unsafe.Pointer(&info)) == nil {
			e.hatValues[i] = info.Value
		} else {
			e.hatValues[i] = 0
		}
	}
}

func (e *evdevInput) read(ctx context.Context, actions chan<- Action, _ int16) error {
	// Limit one read so a busy device cannot starve the other input sources.
	var data [evdevEventSize * 32]byte
	n, err := unix.Read(e.fd, data[:])
	if err == unix.EAGAIN || err == unix.EINTR {
		return nil
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return io.EOF
	}
	if n%evdevEventSize != 0 {
		return fmt.Errorf("incomplete evdev event")
	}
	for offset := 0; offset < n && ctx.Err() == nil; offset += evdevEventSize {
		event := data[offset : offset+evdevEventSize]
		kind := binary.NativeEndian.Uint16(event[16:18])
		code := binary.NativeEndian.Uint16(event[18:20])
		value := int32(binary.NativeEndian.Uint32(event[20:24]))
		if kind == evSyn && code == synDropped {
			e.dropped = true
			continue
		}
		if e.dropped {
			// The kernel requires discarding events through SYN_REPORT and
			// querying current state. Re-sync does not replay held buttons.
			if kind == evSyn && code == synReport {
				e.syncState()
				e.dropped = false
			}
			continue
		}
		switch kind {
		case evKey:
			sendAction(ctx, actions, e.key(code, value))
		case evAbs:
			sendAction(ctx, actions, e.hat(code, value))
		case evRel:
			sendAction(ctx, actions, e.wheel(code, value))
		}
	}
	return nil
}

func (e *evdevInput) key(code uint16, value int32) Action {
	if code > maxKey || value < 0 || value > 2 {
		return Action{}
	}
	if value == 0 {
		e.keys[code/8] &^= 1 << (code % 8)
		return Action{}
	}
	if value == 1 && code == capsLock && !bit(e.keys[:], int(code)) {
		e.caps = !e.caps
	}
	e.keys[code/8] |= 1 << (code % 8)

	binding := evdevBindings[code]
	if binding.action == "" || (value == 2 && !repeatable(binding.action)) {
		return Action{}
	}
	if binding.action == Scroll {
		if code == scrollUpKey {
			return Action{Kind: Scroll, ScrollY: -1, Repeat: value == 2}
		}
		return Action{Kind: Scroll, ScrollY: 1, Repeat: value == 2}
	}
	if binding.action != Text {
		return Action{Kind: binding.action, Repeat: value == 2}
	}
	if bit(e.keys[:], leftCtrl) || bit(e.keys[:], rightCtrl) ||
		bit(e.keys[:], leftAlt) || bit(e.keys[:], rightAlt) ||
		bit(e.keys[:], leftMeta) || bit(e.keys[:], rightMeta) {
		return Action{}
	}
	shift := bit(e.keys[:], leftShift) || bit(e.keys[:], rightShift)
	if binding.normal >= 'a' && binding.normal <= 'z' && e.caps {
		shift = !shift
	}
	character := binding.normal
	if shift {
		character = binding.shifted
	}
	return Action{Kind: Text, Text: string(character)}
}

func (e *evdevInput) wheel(code uint16, value int32) Action {
	steps := 0
	switch {
	case code == relWheelHiRes && e.highResWheel:
		amount := e.wheelRemainder + int(value)
		steps, e.wheelRemainder = amount/wheelDetent, amount%wheelDetent
	case code == relWheel && !e.highResWheel:
		steps = int(value)
	}
	if steps == 0 {
		return Action{}
	}
	return Action{Kind: Scroll, ScrollY: max(-8, min(8, -steps))}
}

func (e *evdevInput) hat(code uint16, value int32) Action {
	if code != hatX && code != hatY {
		return Action{}
	}
	axis := code - hatX
	if !e.hasHat[axis] || value == e.hatValues[axis] || value < -1 || value > 1 {
		return Action{}
	}
	e.hatValues[axis] = value
	// An evdev hat has no repeat event. Each deflection moves focus once.
	switch {
	case value == 0:
		return Action{}
	case axis == 0 && value < 0:
		return Action{Kind: Left}
	case axis == 0:
		return Action{Kind: Right}
	case value < 0:
		return Action{Kind: Up}
	default:
		return Action{Kind: Down}
	}
}

func bit(bitmap []byte, code int) bool {
	return bitmap[code/8]&(1<<(code%8)) != 0
}
