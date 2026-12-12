//go:build linux && (arm64 || amd64)

package drm

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"github.com/NickBevers/iglo-home/internal/display"
)

type hdrState struct {
	restore          []change
	original, output uint32
	signal           display.HDRSignal
}

func (h hdrState) close(fd int) error {
	return errors.Join(deleteBlob(fd, h.output), deleteBlob(fd, h.original))
}

func (d *Display) prepareHDR(signal display.HDRSignal) (state hdrState, updates []change, err error) {
	model, err := os.ReadFile("/proc/device-tree/model")
	if err != nil || !bytes.HasPrefix(model, []byte("Raspberry Pi 4 Model B")) {
		return state, nil, errors.New("HDR scanout requires a Raspberry Pi 4")
	}
	connector, err := readChange(d.fd, d.pipe.connector.id, objectConnector, "Colorspace", "HDR_OUTPUT_METADATA", "EDID")
	if err != nil {
		return state, nil, err
	}
	edid, err := readBlob(d.fd, uint32(connector.values[2].value), 128*256)
	if err != nil || !supportsHDR(edid, signal) {
		return state, nil, errors.New("HDMI display does not advertise the requested HDR transfer")
	}
	connector.values = connector.values[:2]
	plane, err := readChange(d.fd, d.pipe.plane.id, objectPlane, "COLOR_ENCODING", "COLOR_RANGE")
	if err != nil {
		return state, nil, err
	}
	color, err := enumValue(d.fd, connector.values[0], "BT2020_RGB")
	if err != nil {
		return state, nil, err
	}
	encoding, err := enumValue(d.fd, plane.values[0], "ITU-R BT.2020 YCbCr")
	if err != nil {
		return state, nil, err
	}
	levels, err := enumValue(d.fd, plane.values[1], "YCbCr limited range")
	if err != nil {
		return state, nil, err
	}
	if original := uint32(connector.values[1].value); original != 0 {
		data, err := readBlob(d.fd, original, 32)
		if err != nil {
			return state, nil, err
		}
		state.original, err = bytesBlob(d.fd, data)
		if err != nil {
			return state, nil, err
		}
		connector.values[1].value = uint64(state.original)
	}
	state.output, err = bytesBlob(d.fd, hdrMetadata(signal))
	if err != nil {
		return hdrState{}, nil, errors.Join(err, state.close(d.fd))
	}
	state.restore = []change{connector, plane}
	state.signal = signal
	return state, []change{
		d.pipe.connector.change(value("Colorspace", color), value("HDR_OUTPUT_METADATA", uint64(state.output))),
		d.pipe.plane.change(value("COLOR_ENCODING", encoding), value("COLOR_RANGE", levels)),
	}, nil
}

// Pi OS Linux 6.18.65 drm_mode.h and hdmi.h checked on 2026-12-12.
// The type 1 infoframe sets the transfer and leaves unknown mastering fields at zero.
func hdrMetadata(signal display.HDRSignal) []byte {
	data := make([]byte, 32)
	data[4] = byte(signal)
	return data
}

// CTA HDR Static Metadata from Linux 6.18 drm_edid.c, checked on 2026-12-11.
func supportsHDR(edid []byte, signal display.HDRSignal) bool {
	const blockSize = 128
	if len(edid) < blockSize {
		return false
	}
	for i := 1; i <= int(edid[126]) && (i+1)*blockSize <= len(edid); i++ {
		block := edid[i*blockSize : (i+1)*blockSize]
		end := int(block[2])
		if block[0] != 2 || block[1] < 3 || end < 4 || end > 127 {
			continue
		}
		for pos := 4; pos < end; {
			header := block[pos]
			next := pos + 1 + int(header&31)
			if next > end {
				break
			}
			if header>>5 == 7 && next >= pos+4 && block[pos+1] == 6 &&
				block[pos+2]&(1<<signal) != 0 && block[pos+3]&1 != 0 {
				return true
			}
			pos = next
		}
	}
	return false
}

func bytesBlob(fd int, data []byte) (uint32, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	blob := createBlob{data: pointer(&pin, data), length: uint32(len(data))}
	err := ioctl(fd, ioCreateBlob, unsafe.Pointer(&blob))
	return blob.id, err
}

func readBlob(fd int, id, limit uint32) ([]byte, error) {
	blob := getBlob{id: id}
	if err := ioctl(fd, ioGetBlob, unsafe.Pointer(&blob)); err != nil {
		return nil, err
	}
	if blob.length == 0 || blob.length > limit {
		return nil, errors.New("unexpected DRM blob size")
	}
	data := make([]byte, blob.length)
	var pin runtime.Pinner
	defer pin.Unpin()
	blob.data = pointer(&pin, data)
	if err := ioctl(fd, ioGetBlob, unsafe.Pointer(&blob)); err != nil {
		return nil, err
	}
	if int(blob.length) != len(data) {
		return nil, errors.New("DRM blob size changed")
	}
	return data, nil
}

func enumValue(fd int, prop property, name string) (uint64, error) {
	info := propertyInfo{id: prop.id}
	if err := ioctl(fd, ioGetProperty, unsafe.Pointer(&info)); err != nil {
		return 0, err
	}
	entries := make([]struct {
		value uint64
		name  [32]byte
	}, info.enumCount)
	var pin runtime.Pinner
	defer pin.Unpin()
	info.enums = pointer(&pin, entries)
	info.valueCount = 0
	if err := ioctl(fd, ioGetProperty, unsafe.Pointer(&info)); err != nil {
		return 0, err
	}
	for _, entry := range entries {
		if string(bytes.TrimRight(entry.name[:], "\x00")) == name {
			return entry.value, nil
		}
	}
	return 0, fmt.Errorf("DRM enum %q is unavailable", name)
}
