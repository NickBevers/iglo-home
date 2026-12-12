//go:build linux && (arm64 || amd64)

package input

import (
	"bytes"
	"context"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Raspberry Pi OS Linux 6.18.65-1+rpt1 cec.h, checked 2026-12-10.
const (
	cecAdapter       = 'a'
	cecCapLogAddrs   = 1 << 1
	cecCapTransmit   = 1 << 2
	cecModeFollower  = 0x11 // Initiator plus follower
	cecVersion14     = 5
	cecPrimaryPlayer = 4
	cecLogicalPlayer = 3
	cecPlaybackMask  = 1<<4 | 1<<8 | 1<<11
	cecNoVendor      = 0xffffffff
	cecInvalidPhys   = 0xffff
	cecBroadcast     = 15
	cecReceiveOK     = 1
	cecStateChange   = 1
	cecLostMessages  = 2
	// UI page controls are defined in Pi OS Linux 6.18.65 cec.h.
	// Checked on 2026-12-12.
	cecPageUp        = 0x37
	cecPageDown      = 0x38
	cecKeyPressed    = 0x44
	cecKeyReleased   = 0x45
	cecRequestSource = 0x85
	cecSetStreamPath = 0x86
	cecActiveSource  = 0x82

	cecRepeatDelay = 300 * time.Millisecond
	cecRepeatRate  = 120 * time.Millisecond
	cecReleaseWait = 650 * time.Millisecond
)

type cecCaps struct {
	Driver       [32]byte
	Name         [32]byte
	Available    uint32
	Capabilities uint32
	Version      uint32
}

type cecLogAddrs struct {
	Address      [4]byte
	Mask         uint16
	Version      byte
	Count        byte
	Vendor       uint32
	Flags        uint32
	OSDName      [15]byte
	DeviceTypes  [4]byte
	AddressTypes [4]byte
	AllTypes     [4]byte
	Features     [4][12]byte
}

type cecMessage struct {
	TxTimestamp uint64
	RxTimestamp uint64
	Length      uint32
	Timeout     uint32
	Sequence    uint32
	Flags       uint32
	Bytes       [16]byte
	Reply       byte
	RxStatus    byte
	TxStatus    byte
	Arbitration byte
	Nack        byte
	LowDrive    byte
	Errors      byte
	_           byte
}

type cecEvent struct {
	Timestamp uint64
	Kind      uint32
	Flags     uint32
	Physical  uint16
	Mask      uint16
	_         [60]byte // Remainder of the 64 byte event union
}

type cecPress struct {
	code    byte
	pressed bool
	start   uint64
	seen    uint64
	emitted uint64
}

type cecInput struct {
	fd      int
	cfg     LinuxConfig
	state   CECState
	active  bool
	held    [16]cecPress
	canSend bool
}

var cecBindings = map[byte]Kind{
	0x00:        OK,
	0x01:        Up,
	0x02:        Down,
	0x03:        Left,
	0x04:        Right,
	0x09:        Home, // Device root menu
	0x0a:        Menu,
	0x0b:        Menu,
	0x0d:        Back,
	0x10:        Menu,
	0x11:        Menu,
	0x2b:        OK,
	cecPageUp:   Scroll,
	cecPageDown: Scroll,
	0x44:        PlayPause,
	0x45:        Stop,
	0x46:        PlayPause,
	0x48:        Previous,
	0x49:        Next,
	0x4b:        Next,
	0x4c:        Previous,
	0x60:        PlayPause,
	0x61:        PlayPause,
	0x64:        Stop,
}

func openCEC(path string, cfg LinuxConfig) (_ *device, err error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = unix.Close(fd)
		}
	}()

	var caps cecCaps
	if err := ioctl(fd, ioctlNumber(iocRead|iocWrite, cecAdapter, 0, unsafe.Sizeof(caps)), unsafe.Pointer(&caps)); err != nil {
		return nil, fmt.Errorf("read CEC capabilities: %w", err)
	}
	mode := uint32(cecModeFollower)
	if err := ioctl(fd, ioctlNumber(iocWrite, cecAdapter, 9, unsafe.Sizeof(mode)), unsafe.Pointer(&mode)); err != nil {
		return nil, fmt.Errorf("receive CEC commands: %w", err)
	}
	var addresses cecLogAddrs
	if err := ioctl(fd, ioctlNumber(iocRead, cecAdapter, 3, unsafe.Sizeof(addresses)), unsafe.Pointer(&addresses)); err != nil {
		return nil, fmt.Errorf("read CEC addresses: %w", err)
	}
	if addresses.Count == 0 {
		if caps.Capabilities&cecCapLogAddrs == 0 || caps.Available == 0 {
			return nil, fmt.Errorf("CEC adapter cannot claim a playback address")
		}
		addresses = cecLogAddrs{Version: cecVersion14, Count: 1, Vendor: cecNoVendor}
		copy(addresses.OSDName[:], "Iglo Home")
		addresses.DeviceTypes[0] = cecPrimaryPlayer
		addresses.AddressTypes[0] = cecLogicalPlayer
		// The driver keeps the logical address across file handles. Leaving
		// flags clear prevents duplicate input through evdev.
		if err := ioctl(fd, ioctlNumber(iocRead|iocWrite, cecAdapter, 4, unsafe.Sizeof(addresses)), unsafe.Pointer(&addresses)); err != nil {
			return nil, fmt.Errorf("claim CEC playback address: %w", err)
		}
	} else if !hasPlaybackAddress(addresses) {
		return nil, fmt.Errorf("CEC adapter is configured for a different device type")
	}

	physical := uint16(cecInvalidPhys)
	if err := ioctl(fd, ioctlNumber(iocRead, cecAdapter, 1, unsafe.Sizeof(physical)), unsafe.Pointer(&physical)); err != nil {
		return nil, fmt.Errorf("read CEC physical address: %w", err)
	}
	reader := &cecInput{
		fd:      fd,
		cfg:     cfg,
		state:   CECState{PhysicalAddress: physical, LogicalMask: addresses.Mask},
		canSend: caps.Capabilities&cecCapTransmit != 0,
	}
	reader.reportState()
	return &device{fd: fd, events: unix.POLLIN | unix.POLLPRI, receive: reader.read}, nil
}

func hasPlaybackAddress(addresses cecLogAddrs) bool {
	for _, kind := range addresses.AddressTypes[:min(int(addresses.Count), len(addresses.AddressTypes))] {
		if kind == cecLogicalPlayer {
			return true
		}
	}
	return false
}

func (c *cecInput) read(ctx context.Context, actions chan<- Action, revents int16) error {
	if revents&unix.POLLPRI != 0 {
		// Initial and hotplug updates arrive as events rather than messages.
		for eventCount := 0; eventCount < 16 && ctx.Err() == nil; eventCount++ {
			var event cecEvent
			err := ioctl(c.fd, ioctlNumber(iocRead|iocWrite, cecAdapter, 7, unsafe.Sizeof(event)), unsafe.Pointer(&event))
			if err == unix.EAGAIN {
				break
			}
			if err == unix.EINTR {
				continue
			}
			if err != nil {
				return err
			}
			switch event.Kind {
			case cecStateChange:
				c.setState(CECState{PhysicalAddress: event.Physical, LogicalMask: event.Mask})
			case cecLostMessages:
				clear(c.held[:])
			}
		}
	}
	if revents&unix.POLLIN == 0 {
		return nil
	}
	for messageCount := 0; messageCount < 16 && ctx.Err() == nil; messageCount++ {
		var message cecMessage
		err := ioctl(c.fd, ioctlNumber(iocRead|iocWrite, cecAdapter, 6, unsafe.Sizeof(message)), unsafe.Pointer(&message))
		if err == unix.EAGAIN {
			return nil
		}
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if message.Length == 0 || message.Length > uint32(len(message.Bytes)) || message.TxStatus != 0 || message.RxStatus&cecReceiveOK == 0 {
			continue
		}
		payload := message.Bytes[:message.Length]
		action := c.message(payload, message.RxTimestamp)
		if c.cfg.OnCECFrame != nil {
			c.cfg.OnCECFrame(CECFrame{Bytes: bytes.Clone(payload), Action: action})
		}
		sendAction(ctx, actions, action)
	}
	return nil
}

func (c *cecInput) setState(state CECState) {
	if state == c.state {
		return
	}
	c.state = state
	c.active = false
	clear(c.held[:])
	c.reportState()
}

func (c *cecInput) reportState() {
	if c.cfg.OnCECState != nil {
		c.cfg.OnCECState(c.state)
	}
	if c.cfg.AnnounceCEC {
		c.announce()
	}
}

func (c *cecInput) announce() {
	addresses := c.state.LogicalMask & cecPlaybackMask
	if !c.canSend || c.state.PhysicalAddress == cecInvalidPhys || addresses == 0 {
		return
	}
	for _, logical := range []byte{4, 8, 11} {
		if addresses&(1<<logical) == 0 {
			continue
		}
		physical := c.state.PhysicalAddress
		msg := cecMessage{
			Length: 4,
			Bytes:  [16]byte{logical<<4 | cecBroadcast, cecActiveSource, byte(physical >> 8), byte(physical)},
		}
		// Failure to announce does not stop reception. The TV can still
		// select this HDMI input and route keys here.
		c.active = ioctl(c.fd, ioctlNumber(iocRead|iocWrite, cecAdapter, 5, unsafe.Sizeof(msg)), unsafe.Pointer(&msg)) == nil
		return
	}
}

func (c *cecInput) message(payload []byte, timestamp uint64) Action {
	if len(payload) < 2 {
		return Action{}
	}
	source, destination := payload[0]>>4, payload[0]&0xf
	if destination == cecBroadcast {
		switch {
		case payload[1] == cecSetStreamPath && len(payload) >= 4:
			c.active = false
			physical := uint16(payload[2])<<8 | uint16(payload[3])
			if physical == c.state.PhysicalAddress {
				c.announce()
			}
		case payload[1] == cecRequestSource && c.active:
			c.announce()
		case payload[1] == cecActiveSource && c.state.LogicalMask&(1<<source) == 0:
			c.active = false
		}
		return Action{}
	}
	if c.state.LogicalMask&cecPlaybackMask&(1<<destination) == 0 {
		return Action{}
	}
	held := &c.held[source]
	switch payload[1] {
	case cecKeyReleased:
		*held = cecPress{}
	case cecKeyPressed:
		if len(payload) >= 3 {
			return held.press(payload[2], timestamp)
		}
	}
	return Action{}
}

func (held *cecPress) press(code byte, timestamp uint64) Action {
	kind := cecBindings[code]
	action := Action{Kind: kind}
	if code == cecPageUp {
		action.ScrollY = -1
	} else if code == cecPageDown {
		action.ScrollY = 1
	}
	if held.pressed && held.code == code && timestamp >= held.seen && timestamp-held.seen <= uint64(cecReleaseWait) {
		held.seen = timestamp
		// Some remotes repeat Pressed without a Release. A button like OK
		// or Play/Pause fires once; direction starts repeating after a hold.
		if !repeatable(kind) || timestamp-held.start < uint64(cecRepeatDelay) || timestamp-held.emitted < uint64(cecRepeatRate) {
			return Action{}
		}
		held.emitted = timestamp
		action.Repeat = true
		return action
	}
	*held = cecPress{code: code, pressed: true, start: timestamp, seen: timestamp, emitted: timestamp}
	return action
}
