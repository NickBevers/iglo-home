//go:build linux && (arm64 || amd64)

package drm

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"runtime"
	"slices"
	"unsafe"

	"github.com/NickBevers/iglo-home/internal/display"
)

const queryAttempts = 4

type property struct {
	id    uint32
	value uint64
}

type object struct {
	id    uint32
	props map[string]property
}

type output struct {
	name  string
	modes []modeInfo
	id    uint32
	crtc  uint32
	mask  uint32
}

type pipeline struct {
	name      string
	modes     []modeInfo
	connector object
	crtc      object
	plane     object
	format    uint32
}

func resourceIDs(fd int) (crtcs, connectors []uint32, err error) {
	var info cardResources
	if err := ioctl(fd, ioGetResources, unsafe.Pointer(&info)); err != nil {
		return nil, nil, err
	}
	for range queryAttempts {
		crtcs = make([]uint32, info.crtcCount)
		connectors = make([]uint32, info.connectorCount)
		var pin runtime.Pinner
		info.crtcIDs, info.connectorIDs = pointer(&pin, crtcs), pointer(&pin, connectors)
		// FB and encoder IDs are unused. A zero capacity never asks to copy them.
		info.fbCount, info.encoderCount = 0, 0
		err := ioctl(fd, ioGetResources, unsafe.Pointer(&info))
		pin.Unpin()
		if err != nil {
			return nil, nil, err
		}
		if info.crtcCount <= uint32(len(crtcs)) && info.connectorCount <= uint32(len(connectors)) {
			return crtcs[:info.crtcCount], connectors[:info.connectorCount], nil
		}
	}
	return nil, nil, errors.New("DRM connector topology kept changing")
}

func connectorIDs(fd int, id uint32, probe bool) (connectorInfo, error) {
	info := connectorInfo{id: id}
	if !probe {
		// A count of one avoids an EDID reprobe when looking at other outputs.
		scratch := make([]modeInfo, 1)
		var pin runtime.Pinner
		defer pin.Unpin()
		info.modeCount, info.modes = 1, pointer(&pin, scratch)
	}
	err := ioctl(fd, ioGetConnector, unsafe.Pointer(&info))
	return info, err
}

func connectorModes(fd int, info connectorInfo) ([]modeInfo, []uint32, error) {
	for range queryAttempts {
		if info.modeCount == 0 || info.connection != connectorConnected {
			return nil, nil, errors.New("HDMI connector has no display modes")
		}
		modes := make([]modeInfo, info.modeCount)
		encoders := make([]uint32, info.encoderCount)
		var pin runtime.Pinner
		info.modes, info.encoders = pointer(&pin, modes), pointer(&pin, encoders)
		info.propCount = 0
		err := ioctl(fd, ioGetConnector, unsafe.Pointer(&info))
		pin.Unpin()
		if err != nil {
			return nil, nil, err
		}
		if info.modeCount == uint32(len(modes)) && info.encoderCount == uint32(len(encoders)) {
			return modes, encoders, nil
		}
	}
	return nil, nil, errors.New("HDMI modes kept changing")
}

func hdmiName(info connectorInfo) string {
	switch info.kind {
	case connectorHDMIA:
		return fmt.Sprintf("HDMI-A-%d", info.kindID)
	case connectorHDMIB:
		return fmt.Sprintf("HDMI-B-%d", info.kindID)
	default:
		return ""
	}
}

func properties(fd int, id, kind uint32) (map[string]property, error) {
	info := objectProperties{id: id, kind: kind}
	if err := ioctl(fd, ioGetProperties, unsafe.Pointer(&info)); err != nil {
		return nil, err
	}
	for range queryAttempts {
		ids := make([]uint32, info.count)
		values := make([]uint64, info.count)
		var pin runtime.Pinner
		info.props, info.values = pointer(&pin, ids), pointer(&pin, values)
		err := ioctl(fd, ioGetProperties, unsafe.Pointer(&info))
		pin.Unpin()
		if err != nil {
			return nil, err
		}
		if info.count > uint32(len(ids)) {
			continue
		}
		result := make(map[string]property, info.count)
		for index, id := range ids[:info.count] {
			p := propertyInfo{id: id}
			if err := ioctl(fd, ioGetProperty, unsafe.Pointer(&p)); err != nil {
				return nil, err
			}
			result[string(bytes.TrimRight(p.name[:], "\x00"))] = property{id: id, value: values[index]}
		}
		return result, nil
	}
	return nil, errors.New("DRM properties kept changing")
}

func planeIDs(fd int) ([]uint32, error) {
	var info planeResources
	if err := ioctl(fd, ioGetPlaneIDs, unsafe.Pointer(&info)); err != nil {
		return nil, err
	}
	for range queryAttempts {
		ids := make([]uint32, info.count)
		var pin runtime.Pinner
		info.ids = pointer(&pin, ids)
		err := ioctl(fd, ioGetPlaneIDs, unsafe.Pointer(&info))
		pin.Unpin()
		if err != nil {
			return nil, err
		}
		if info.count <= uint32(len(ids)) {
			return ids[:info.count], nil
		}
	}
	return nil, errors.New("DRM planes kept changing")
}

func planeFormats(fd int, info planeInfo) ([]uint32, error) {
	for range queryAttempts {
		formats := make([]uint32, info.formatCount)
		var pin runtime.Pinner
		info.formats = pointer(&pin, formats)
		err := ioctl(fd, ioGetPlane, unsafe.Pointer(&info))
		pin.Unpin()
		if err != nil {
			return nil, err
		}
		if info.formatCount == uint32(len(formats)) {
			return formats, nil
		}
	}
	return nil, errors.New("DRM plane formats kept changing")
}

func primary(fd int, crtcIndex int) (object, uint32, error) {
	ids, err := planeIDs(fd)
	if err != nil {
		return object{}, 0, err
	}
	for _, id := range ids {
		info := planeInfo{id: id}
		if err := ioctl(fd, ioGetPlane, unsafe.Pointer(&info)); err != nil {
			return object{}, 0, err
		}
		if info.possibleCRTCs&(1<<crtcIndex) == 0 {
			continue
		}
		props, err := properties(fd, id, objectPlane)
		if err != nil {
			return object{}, 0, err
		}
		if props["type"].value != primaryPlane {
			continue
		}
		formats, err := planeFormats(fd, info)
		if err != nil {
			return object{}, 0, err
		}
		for _, format := range []uint32{formatXBGR, formatXRGB} {
			if slices.Contains(formats, format) {
				return object{id, props}, format, nil
			}
		}
	}
	return object{}, 0, errors.New("no compatible RGB primary plane")
}

func findPipeline(fd int, wanted string) (pipeline, error) {
	crtcs, connectors, err := resourceIDs(fd)
	if err != nil {
		return pipeline{}, err
	}
	var candidates []output
	used := make(map[uint32]int)
	for _, id := range connectors {
		info, err := connectorIDs(fd, id, false)
		if err != nil {
			return pipeline{}, err
		}
		name := hdmiName(info)
		if name != "" && (wanted == "" || wanted == name) {
			info, err = connectorIDs(fd, id, true)
			if err != nil {
				return pipeline{}, err
			}
		}
		var crtc uint32
		if info.encoder != 0 {
			encoder := encoderInfo{id: info.encoder}
			if err := ioctl(fd, ioGetEncoder, unsafe.Pointer(&encoder)); err != nil {
				return pipeline{}, err
			}
			crtc = encoder.crtc
			if crtc != 0 {
				used[crtc]++
			}
		}
		if name == "" || (wanted != "" && wanted != name) || info.connection != connectorConnected || info.modeCount == 0 {
			continue
		}
		modes, encoders, err := connectorModes(fd, info)
		if err != nil {
			return pipeline{}, err
		}
		var mask uint32
		for _, id := range encoders {
			encoder := encoderInfo{id: id}
			if err := ioctl(fd, ioGetEncoder, unsafe.Pointer(&encoder)); err != nil {
				return pipeline{}, err
			}
			mask |= encoder.possibleCRTCs
		}
		candidates = append(candidates, output{name: name, modes: modes, id: id, crtc: crtc, mask: mask})
	}
	if len(candidates) == 0 {
		return pipeline{}, errors.New("no matching connected HDMI output")
	}

	var failures []error
	for _, candidate := range candidates {
		connection, err := properties(fd, candidate.id, objectConnector)
		if err != nil {
			return pipeline{}, err
		}
		for index, id := range crtcs {
			// Keep an active output on its current CRTC. Avoid taking over
			// a controller shared by another connector, including clones.
			if candidate.crtc != 0 {
				if id != candidate.crtc || used[id] != 1 {
					continue
				}
			} else if used[id] > 0 || candidate.mask&(1<<index) == 0 {
				continue
			}
			crtc, err := properties(fd, id, objectCRTC)
			if err != nil {
				return pipeline{}, err
			}
			plane, format, err := primary(fd, index)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s CRTC %d: %w", candidate.name, id, err))
				continue
			}
			return pipeline{
				name: candidate.name, modes: menuModes(candidate.modes),
				connector: object{candidate.id, connection}, crtc: object{id, crtc},
				plane: plane, format: format,
			}, nil
		}
	}
	return pipeline{}, errors.Join(errors.New("no free HDMI display controller with a primary plane"), errors.Join(failures...))
}

func menuModes(modes []modeInfo) []modeInfo {
	rm := func(mode modeInfo) bool {
		return mode.width == 0 || mode.height == 0 || mode.flags&(modeInterlace|modeDblScan) != 0 ||
			mode.width > 4096 || mode.height > 2160 || mode.refresh < 24 || mode.refresh > 60
	}
	sorted := slices.DeleteFunc(slices.Clone(modes), rm)
	slices.SortStableFunc(sorted, func(a, b modeInfo) int {
		// Compare the visible menu area. A wider cinema mode adds bars
		// without increasing the displayed area of a 16:9 interface.
		left, right := destination(a), destination(b)
		leftArea, rightArea := left.Dx()*left.Dy(), right.Dx()*right.Dy()
		if leftArea != rightArea {
			return rightArea - leftArea
		}
		leftBars := int(a.width)*int(a.height) - leftArea
		rightBars := int(b.width)*int(b.height) - rightArea
		if leftBars != rightBars {
			return leftBars - rightBars
		}
		if a.refresh != b.refresh {
			return int(b.refresh) - int(a.refresh)
		}
		return int(b.kind&modePreferred) - int(a.kind&modePreferred)
	})
	return sorted
}

func destination(mode modeInfo) image.Rectangle {
	w, h := int(mode.width), int(mode.height)
	fitW, fitH := w, h
	if w*display.Height > h*display.Width {
		fitW = h * display.Width / display.Height
	} else {
		fitH = w * display.Height / display.Width
	}
	left, top := (w-fitW)/2, (h-fitH)/2
	return image.Rect(left, top, left+fitW, top+fitH)
}

type change struct {
	object uint32
	values []property
}

// set makes one atomic update for all the objects involved. A blocking
// commit without the nonblocking flag waits for the KMS flip to complete.
func set(fd int, flags uint32, changes ...change) error {
	var ids, counts, props []uint32
	var values []uint64
	for _, change := range changes {
		if len(change.values) == 0 {
			continue
		}
		ids = append(ids, change.object)
		counts = append(counts, uint32(len(change.values)))
		for _, p := range change.values {
			if p.id == 0 {
				return errors.New("required DRM object property is missing")
			}
			props = append(props, p.id)
			values = append(values, p.value)
		}
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	request := atomicRequest{
		flags: flags, count: uint32(len(ids)),
		objects: pointer(&pin, ids), counts: pointer(&pin, counts),
		properties: pointer(&pin, props), values: pointer(&pin, values),
	}
	return ioctl(fd, ioAtomic, unsafe.Pointer(&request))
}

func (o object) change(pairs ...namedValue) change {
	c := change{object: o.id, values: make([]property, len(pairs))}
	for i, pair := range pairs {
		c.values[i] = property{o.props[pair.name].id, pair.value}
	}
	return c
}

type namedValue struct {
	name  string
	value uint64
}

func value(name string, value uint64) namedValue { return namedValue{name, value} }

func modeBlob(fd int, mode modeInfo) (uint32, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	blob := createBlob{
		data: pointer(&pin, []modeInfo{mode}), length: uint32(unsafe.Sizeof(mode)),
	}
	err := ioctl(fd, ioCreateBlob, unsafe.Pointer(&blob))
	return blob.id, err
}

func cloneMode(fd int, original uint32) (uint32, error) {
	if original == 0 {
		return 0, nil
	}
	mode := make([]modeInfo, 1)
	var pin runtime.Pinner
	defer pin.Unpin()
	length := uint32(unsafe.Sizeof(modeInfo{}))
	data := getBlob{id: original, length: length, data: pointer(&pin, mode)}
	if err := ioctl(fd, ioGetBlob, unsafe.Pointer(&data)); err != nil {
		return 0, err
	}
	if data.length != length {
		return 0, errors.New("DRM mode blob has an unexpected size")
	}
	return modeBlob(fd, mode[0])
}

func deleteBlob(fd int, id uint32) error {
	if id == 0 {
		return nil
	}
	return ioctl(fd, ioDestroyBlob, unsafe.Pointer(&id))
}
