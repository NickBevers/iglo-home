//go:build linux && (arm64 || amd64)

// Package drm presents the menu through Linux DRM and KMS.
package drm

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/NickBevers/iglo-home/internal/display"
	"golang.org/x/sys/unix"
)

type Display struct {
	mu     sync.Mutex
	fd     int
	device string
	pipe   pipeline
	mode   modeInfo
	blob   uint32
	saved  savedState
	hdr    hdrState
	buf    [2]buffer
	front  int
	shown  time.Time // the last flip of Present
	master bool
	active bool
	closed bool
}

var _ display.HDRDisplay = (*Display)(nil)

type buffer struct {
	id, handle uint32
	pixels     *image.RGBA
}

type savedState struct {
	mode    uint32
	restore []change
}

// Open finds a connected HDMI output and takes DRM master. Leave device and
// connector empty to discover them. Connector names look like HDMI-A-1.
func Open(device, connector string) (*Display, error) {
	devices := []string{device}
	if device == "" {
		devices, _ = filepath.Glob("/dev/dri/card[0-9]*")
		if len(devices) == 0 {
			return nil, errors.New("no DRM card found in /dev/dri")
		}
	}
	var failures []error
	for _, path := range devices {
		screen, err := openCard(path, connector)
		if err == nil {
			return screen, nil
		}
		failures = append(failures, fmt.Errorf("%s: %w", path, err))
	}
	return nil, errors.Join(failures...)
}

func openCard(device, connector string) (*Display, error) {
	fd, err := unix.Open(device, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	d := &Display{fd: fd, device: device}
	opened := false
	defer func() {
		if !opened {
			_ = d.Close()
		}
	}()
	if err := ioctl(fd, ioSetMaster, nil); err != nil {
		return nil, fmt.Errorf("take DRM master: %w", err)
	}
	d.master = true
	capability := clientCap{capAtomic, 1}
	if err := ioctl(fd, ioSetClientCap, unsafe.Pointer(&capability)); err != nil {
		return nil, fmt.Errorf("enable atomic KMS: %w", err)
	}
	d.pipe, err = findPipeline(fd, connector)
	if err != nil {
		return nil, err
	}
	for i := range d.buf {
		d.buf[i], err = newBuffer(fd, d.pipe.format)
		if err != nil {
			return nil, fmt.Errorf("allocate scanout buffer: %w", err)
		}
	}
	d.saved, err = d.snapshot()
	if err != nil {
		return nil, fmt.Errorf("save current DRM state: %w", err)
	}
	if err := d.activate(disablePlanes(d.saved.restore[3:])); err != nil {
		return nil, err
	}
	opened = true
	return d, nil
}

func (d *Display) activate(disabled []change) error {
	var failures []error
	for _, mode := range d.pipe.modes {
		blob, err := modeBlob(d.fd, mode)
		if err != nil {
			return fmt.Errorf("create DRM mode blob: %w", err)
		}
		changes := append(d.scanout(mode, blob), disabled...)
		err = set(d.fd, atomicTestOnly|atomicAllowModeset, changes...)
		if err == nil {
			err = set(d.fd, atomicAllowModeset, changes...)
		}
		if err == nil {
			d.mode = mode
			d.blob = blob
			d.active = true
			return nil
		}
		_ = deleteBlob(d.fd, blob)
		failures = append(failures, fmt.Errorf("%dx%d at %d Hz: %w", mode.width, mode.height, mode.refresh, err))
	}
	return errors.Join(errors.New("could not set an HDMI menu mode"), errors.Join(failures...))
}

func (d *Display) scanout(mode modeInfo, blob uint32) []change {
	dest := destination(mode)
	p := d.pipe
	changes := []change{
		p.connector.change(value("CRTC_ID", uint64(p.crtc.id))),
		p.crtc.change(value("MODE_ID", uint64(blob)), value("ACTIVE", 1)),
		p.plane.change(
			value("FB_ID", uint64(d.buf[d.front].id)), value("CRTC_ID", uint64(p.crtc.id)),
			value("SRC_X", 0), value("SRC_Y", 0), value("SRC_W", display.Width<<16), value("SRC_H", display.Height<<16),
			value("CRTC_X", uint64(dest.Min.X)), value("CRTC_Y", uint64(dest.Min.Y)), value("CRTC_W", uint64(dest.Dx())), value("CRTC_H", uint64(dest.Dy())),
		),
	}
	return changes
}

var planeProperties = []string{"FB_ID", "CRTC_ID", "SRC_X", "SRC_Y", "SRC_W", "SRC_H", "CRTC_X", "CRTC_Y", "CRTC_W", "CRTC_H"}

func readChange(fd int, id, kind uint32, names ...string) (change, error) {
	props, err := properties(fd, id, kind)
	if err != nil {
		return change{}, err
	}
	result := change{object: id, values: make([]property, len(names))}
	for i, name := range names {
		prop, ok := props[name]
		if !ok {
			return change{}, fmt.Errorf("DRM object %d is missing %s", id, name)
		}
		result.values[i] = prop
	}
	return result, nil
}

func (d *Display) snapshot() (savedState, error) {
	p := d.pipe
	connection, err := readChange(d.fd, p.connector.id, objectConnector, "CRTC_ID")
	if err != nil {
		return savedState{}, err
	}
	if crtc := connection.values[0].value; crtc != 0 && crtc != uint64(p.crtc.id) {
		return savedState{}, errors.New("HDMI connector changed display controller")
	}
	crtc, err := readChange(d.fd, p.crtc.id, objectCRTC, "MODE_ID", "ACTIVE")
	if err != nil {
		return savedState{}, err
	}
	plane, err := readChange(d.fd, p.plane.id, objectPlane, planeProperties...)
	if err != nil {
		return savedState{}, err
	}
	state := savedState{restore: []change{connection, crtc, plane}}
	overlays, err := d.activeOverlays()
	if err != nil {
		return savedState{}, err
	}
	state.restore = append(state.restore, overlays...)
	// The driver can release its old mode blob when the new mode is applied.
	// Keep an owned copy until the previous mode has been restored.
	state.mode, err = cloneMode(d.fd, uint32(crtc.values[0].value))
	if err != nil {
		return savedState{}, err
	}
	crtc.values[0].value = uint64(state.mode)
	return state, nil
}

func (d *Display) activeOverlays() ([]change, error) {
	ids, err := planeIDs(d.fd)
	if err != nil {
		return nil, err
	}
	var overlays []change
	for _, id := range ids {
		if id == d.pipe.plane.id {
			continue
		}
		info := planeInfo{id: id}
		if err := ioctl(d.fd, ioGetPlane, unsafe.Pointer(&info)); err != nil {
			return nil, err
		}
		if info.crtc != d.pipe.crtc.id || info.fb == 0 {
			continue
		}
		overlay, err := readChange(d.fd, id, objectPlane, planeProperties...)
		if err != nil {
			return nil, err
		}
		overlays = append(overlays, overlay)
	}
	return overlays, nil
}

func disablePlanes(overlays []change) []change {
	var disabled []change
	for _, overlay := range overlays {
		disabled = append(disabled, change{object: overlay.object, values: []property{
			{id: overlay.values[0].id}, {id: overlay.values[1].id},
		}})
	}
	return disabled
}

// Mode reports the last configured menu output mode.
func (d *Display) Mode() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return fmt.Sprintf("%s %d × %d at %d Hz", d.pipe.name, d.mode.width, d.mode.height, d.mode.refresh)
}

func (d *Display) Present(frame *image.RGBA, regions ...image.Rectangle) error {
	if frame == nil || frame.Bounds() != display.Bounds() {
		return fmt.Errorf("display needs a %dx%d frame", display.Width, display.Height)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("DRM display is closed")
	}
	if !d.active {
		return nil
	}
	if len(regions) == 0 {
		regions = []image.Rectangle{display.Bounds()}
	}
	front, back := d.buf[d.front], d.buf[1-d.front]
	hasDamage := false
	for _, region := range regions {
		region = region.Intersect(frame.Bounds())
		if !region.Empty() {
			copyPixels(back.pixels, frame, region, d.pipe.format == formatXRGB)
			hasDamage = true
		}
	}
	if !hasDamage {
		return nil
	}
	if err := d.flip(back); err != nil {
		// The failed update never became visible. Undo its writes to the
		// spare buffer so the next partial update starts from the same frame.
		for _, region := range regions {
			copyPixels(back.pixels, front.pixels, region, false)
		}
		return fmt.Errorf("flip DRM framebuffer: %w", err)
	}
	d.front, d.shown = 1-d.front, time.Now()
	// The old front buffer is free after the blocking flip. Mirror only the
	// written regions so it can be used as the next back buffer.
	for _, region := range regions {
		copyPixels(front.pixels, back.pixels, region, false)
	}
	return nil
}

// Shown is when the last presented frame came on screen.
func (d *Display) Shown() time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.shown
}

func (d *Display) Release() error {
	return d.ReleaseWithFrame(nil)
}

func (d *Display) ReleaseWithFrame(frame *image.RGBA) error {
	return d.releaseFrame(frame, display.SDR)
}

func (d *Display) ReleaseHDRFrame(frame *image.RGBA, signal display.HDRSignal) error {
	return d.releaseFrame(frame, signal)
}

func (d *Display) releaseFrame(frame *image.RGBA, signal display.HDRSignal) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("DRM display is closed")
	}
	if !d.master {
		return nil
	}
	if !d.active {
		return nil
	}
	// mpv 0.40.0 saves the scanout it takes over and restores it on exit.
	// Checked in drm_common.c on 2026-12-11. Park the spare buffer on HDMI
	// and keep the original menu buffer ready for the return.
	front, spare := d.buf[d.front], d.buf[1-d.front]
	var updates []change
	if signal != display.SDR {
		var err error
		d.hdr, updates, err = d.prepareHDR(signal)
		if err != nil {
			return err
		}
	}
	clear(spare.pixels.Pix)
	if frame != nil {
		d.copyReleasedPixels(spare.pixels, frame)
	}
	err := d.flipTransition(spare, updates)
	if err != nil {
		copyPixels(spare.pixels, front.pixels, display.Bounds(), false)
		return fmt.Errorf("show playback transition: %w", errors.Join(err, d.clearHDR()))
	}
	if err := ioctl(d.fd, ioDropMaster, nil); err != nil {
		reapply := d.flipTransition(front, d.hdr.restore)
		if reapply == nil {
			copyPixels(spare.pixels, front.pixels, display.Bounds(), false)
			err = errors.Join(err, d.clearHDR())
		} else {
			err = errors.Join(err, display.ErrRestore)
		}
		d.active = reapply == nil
		return fmt.Errorf("drop DRM master: %w", errors.Join(err, reapply))
	}
	d.active = false
	d.master = false
	return nil
}

func (d *Display) UpdateReleasedFrame(frame *image.RGBA) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.active || d.master || d.closed {
		return
	}
	spare := d.buf[1-d.front].pixels
	if frame == nil {
		clear(spare.Pix)
		return
	}
	d.copyReleasedPixels(spare, frame)
}

// PresentHidden writes to the menu buffer, which leaves the screen with a
// release and comes back with Acquire. On screen it would tear.
func (d *Display) PresentHidden(frame *image.RGBA, regions ...image.Rectangle) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.active || d.master || d.closed {
		return
	}
	for _, region := range regions {
		if region = region.Intersect(frame.Bounds()); !region.Empty() {
			copyPixels(d.buf[d.front].pixels, frame, region, d.pipe.format == formatXRGB)
		}
	}
}

func (d *Display) flipTransition(buffer buffer, updates []change) error {
	if len(updates) == 0 {
		return d.flip(buffer)
	}
	updates = append(updates, d.pipe.plane.change(value("FB_ID", uint64(buffer.id))))
	if err := set(d.fd, atomicTestOnly|atomicAllowModeset, updates...); err != nil {
		return err
	}
	return set(d.fd, atomicAllowModeset, updates...)
}

func (d *Display) clearHDR() error {
	err := d.hdr.close(d.fd)
	d.hdr = hdrState{}
	return err
}

func (d *Display) copyReleasedPixels(dst, src *image.RGBA) {
	swap := d.pipe.format == formatXRGB
	if d.hdr.output != 0 {
		copyHDR(dst, src, swap, d.hdr.signal)
		return
	}
	copyPixels(dst, src, src.Bounds(), swap)
}

func (d *Display) flip(buffer buffer) error {
	return set(d.fd, 0, d.pipe.plane.change(value("FB_ID", uint64(buffer.id))))
}

func (d *Display) Acquire() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("DRM display is closed")
	}
	if d.active {
		return nil
	}
	if !d.master {
		if err := ioctl(d.fd, ioSetMaster, nil); err != nil {
			return fmt.Errorf("retake DRM master: %w", err)
		}
		d.master = true
	}
	oldMode := d.blob
	overlays, err := d.activeOverlays()
	if err == nil {
		err = d.activate(append(disablePlanes(overlays), d.hdr.restore...))
	}
	if err != nil {
		drop := ioctl(d.fd, ioDropMaster, nil)
		d.master = drop != nil
		return errors.Join(fmt.Errorf("take back DRM display: %w", err), drop)
	}
	copyPixels(d.buf[1-d.front].pixels, d.buf[d.front].pixels, display.Bounds(), false)
	return errors.Join(deleteBlob(d.fd, oldMode), d.clearHDR())
}

func (d *Display) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	d.closed = true
	var err error
	if d.master && d.blob != 0 {
		err = set(d.fd, atomicAllowModeset, append(d.saved.restore, d.hdr.restore...)...)
	}
	for _, buffer := range d.buf {
		err = errors.Join(err, buffer.close(d.fd))
	}
	return errors.Join(err, d.clearHDR(), d.clearModes(), unix.Close(d.fd))
}

func (d *Display) clearModes() error {
	err := errors.Join(deleteBlob(d.fd, d.blob), deleteBlob(d.fd, d.saved.mode))
	d.blob, d.saved = 0, savedState{}
	return err
}

func newBuffer(fd int, format uint32) (buffer, error) {
	request := createDumb{width: display.Width, height: display.Height, bpp: 32}
	if err := ioctl(fd, ioCreateDumb, unsafe.Pointer(&request)); err != nil {
		return buffer{}, err
	}
	b := buffer{handle: request.handle}
	ready := false
	defer func() {
		if !ready {
			_ = b.close(fd)
		}
	}()
	if request.pitch < display.Width*4 || request.size < uint64(request.pitch)*display.Height || request.size > uint64(^uint(0)>>1) {
		return buffer{}, errors.New("invalid DRM framebuffer size or pitch")
	}
	info := framebufferInfo{
		width: display.Width, height: display.Height, format: format,
		handles: [4]uint32{request.handle}, pitches: [4]uint32{request.pitch},
	}
	if err := ioctl(fd, ioAddFB, unsafe.Pointer(&info)); err != nil {
		return buffer{}, err
	}
	b.id = info.id
	mapping := mapDumb{handle: request.handle}
	if err := ioctl(fd, ioMapDumb, unsafe.Pointer(&mapping)); err != nil {
		return buffer{}, err
	}
	pixels, err := unix.Mmap(fd, int64(mapping.offset), int(request.size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return buffer{}, err
	}
	b.pixels = &image.RGBA{Pix: pixels, Stride: int(request.pitch), Rect: display.Bounds()}
	clear(pixels)
	ready = true
	return b, nil
}

func (b buffer) close(fd int) error {
	var err error
	if b.pixels != nil {
		err = unix.Munmap(b.pixels.Pix)
	}
	if b.id != 0 {
		err = errors.Join(err, ioctl(fd, ioRemoveFB, unsafe.Pointer(&b.id)))
	}
	if b.handle != 0 {
		err = errors.Join(err, ioctl(fd, ioDestroyDumb, unsafe.Pointer(&b.handle)))
	}
	return err
}
