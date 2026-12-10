//go:build linux && (arm64 || amd64)

package drm

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Checked on 2026-12-10 against Raspberry Pi OS Lite 64 bit, kernel
// 6.18.65+rpt-rpi-v8. The layouts and requests were verified against
// drm.h, drm_mode.h and drm_fourcc.h in linux-libc-dev 6.18.65-1+rpt1.
// Linux arm64 uses the generic ioctl encoding from asm-generic/ioctl.h.
const (
	ioWrite = 1 << 30
	ioRead  = 2 << 30
	drmType = 'd' << 8

	ioSetClientCap  = ioWrite | unsafe.Sizeof(clientCap{})<<16 | drmType | 0x0d
	ioSetMaster     = drmType | 0x1e
	ioDropMaster    = drmType | 0x1f
	ioGetResources  = ioRead | ioWrite | unsafe.Sizeof(cardResources{})<<16 | drmType | 0xa0
	ioGetEncoder    = ioRead | ioWrite | unsafe.Sizeof(encoderInfo{})<<16 | drmType | 0xa6
	ioGetConnector  = ioRead | ioWrite | unsafe.Sizeof(connectorInfo{})<<16 | drmType | 0xa7
	ioGetProperty   = ioRead | ioWrite | unsafe.Sizeof(propertyInfo{})<<16 | drmType | 0xaa
	ioGetBlob       = ioRead | ioWrite | unsafe.Sizeof(getBlob{})<<16 | drmType | 0xac
	ioRemoveFB      = ioRead | ioWrite | unsafe.Sizeof(uint32(0))<<16 | drmType | 0xaf
	ioCreateDumb    = ioRead | ioWrite | unsafe.Sizeof(createDumb{})<<16 | drmType | 0xb2
	ioMapDumb       = ioRead | ioWrite | unsafe.Sizeof(mapDumb{})<<16 | drmType | 0xb3
	ioDestroyDumb   = ioRead | ioWrite | unsafe.Sizeof(uint32(0))<<16 | drmType | 0xb4
	ioGetPlaneIDs   = ioRead | ioWrite | unsafe.Sizeof(planeResources{})<<16 | drmType | 0xb5
	ioGetPlane      = ioRead | ioWrite | unsafe.Sizeof(planeInfo{})<<16 | drmType | 0xb6
	ioAddFB         = ioRead | ioWrite | unsafe.Sizeof(framebufferInfo{})<<16 | drmType | 0xb8
	ioGetProperties = ioRead | ioWrite | unsafe.Sizeof(objectProperties{})<<16 | drmType | 0xb9
	ioAtomic        = ioRead | ioWrite | unsafe.Sizeof(atomicRequest{})<<16 | drmType | 0xbc
	ioCreateBlob    = ioRead | ioWrite | unsafe.Sizeof(createBlob{})<<16 | drmType | 0xbd
	ioDestroyBlob   = ioRead | ioWrite | unsafe.Sizeof(uint32(0))<<16 | drmType | 0xbe

	capAtomic = 3

	objectCRTC      = 0xcccccccc
	objectConnector = 0xc0c0c0c0
	objectPlane     = 0xeeeeeeee

	connectorHDMIA     = 11
	connectorHDMIB     = 12
	connectorConnected = 1
	primaryPlane       = 1

	modePreferred = 1 << 3
	modeInterlace = 1 << 4
	modeDblScan   = 1 << 5

	atomicTestOnly     = 0x100
	atomicAllowModeset = 0x400
)

type clientCap struct {
	capability uint64
	value      uint64
}

type cardResources struct {
	fbIDs, crtcIDs, connectorIDs, encoderIDs         uint64
	fbCount, crtcCount, connectorCount, encoderCount uint32
	minWidth, maxWidth, minHeight, maxHeight         uint32
}

type modeInfo struct {
	clock                                       uint32
	width, hsyncStart, hsyncEnd, htotal, hskew  uint16
	height, vsyncStart, vsyncEnd, vtotal, vscan uint16
	refresh, flags, kind                        uint32
	name                                        [32]byte
}

type encoderInfo struct {
	id, kind, crtc, possibleCRTCs, possibleClones uint32
}

type connectorInfo struct {
	encoders, modes, props, values        uint64
	modeCount, propCount, encoderCount    uint32
	encoder, id, kind, kindID, connection uint32
	widthMM, heightMM, subpixel, pad      uint32
}

type propertyInfo struct {
	values, enums         uint64
	id, flags             uint32
	name                  [32]byte
	valueCount, enumCount uint32
}

type objectProperties struct {
	props, values   uint64
	count, id, kind uint32
	_               uint32
}

type planeResources struct {
	ids   uint64
	count uint32
	_     uint32
}

type planeInfo struct {
	id, crtc, fb, possibleCRTCs, gammaSize, formatCount uint32
	formats                                             uint64
}

type createDumb struct {
	height, width, bpp, flags, handle, pitch uint32
	size                                     uint64
}

type mapDumb struct {
	handle, pad uint32
	offset      uint64
}

type framebufferInfo struct {
	id, width, height, format, flags uint32
	handles, pitches, offsets        [4]uint32
	_                                uint32
	modifiers                        [4]uint64
}

type getBlob struct {
	id, length uint32
	data       uint64
}

type createBlob struct {
	data       uint64
	length, id uint32
}

type atomicRequest struct {
	flags, count                        uint32
	objects, counts, properties, values uint64
	reserved, userData                  uint64
}

func ioctl(fd int, request uintptr, argument unsafe.Pointer) error {
	// Syscall keeps the directly passed pointer alive until ioctl returns.
	// Pointers carried inside a UAPI structure are pinned separately.
	for {
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), request, uintptr(argument))
		switch errno {
		case 0:
			return nil
		case unix.EINTR:
			continue
		default:
			return errno
		}
	}
}

// pointer pins a slice whose address is carried as a 64 bit integer by DRM.
func pointer[T any](pin *runtime.Pinner, data []T) uint64 {
	if len(data) == 0 {
		return 0
	}
	pin.Pin(&data[0])
	return uint64(uintptr(unsafe.Pointer(&data[0])))
}
