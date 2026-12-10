package input

import "errors"

var ErrLinuxUnsupported = errors.New("evdev and CEC require Linux on arm64 or amd64")

// LinuxConfig selects the input devices used by RunLinux. With no paths the
// reader discovers evdev devices and uses /dev/cec0. AnnounceCEC makes the
// Pi the active HDMI source on connection. Callbacks run in the reader,
// so they should return quickly.
type LinuxConfig struct {
	EvdevPaths   []string
	CECDevice    string
	DisableEvdev bool
	DisableCEC   bool
	AnnounceCEC  bool
	OnError      func(error)
	OnCECState   func(CECState)
	OnCECFrame   func(CECFrame)
}

// CECState is the adapter's current physical address and logical address mask.
type CECState struct {
	PhysicalAddress uint16
	LogicalMask     uint16
}

// CECFrame contains a received message and any action it produced.
type CECFrame struct {
	Bytes  []byte
	Action Action
}
