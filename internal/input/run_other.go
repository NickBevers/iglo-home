//go:build !linux || (!arm64 && !amd64)

package input

import "context"

// RunLinux reports that hardware input is unavailable on this platform.
func RunLinux(context.Context, LinuxConfig, chan<- Action) error {
	return ErrLinuxUnsupported
}
