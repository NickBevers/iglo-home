//go:build linux && (arm64 || amd64)

package drm

import (
	"image"
	"testing"
	"unsafe"
)

// These values were checked by compiling C static assertions against the
// exported arm64 linux-libc-dev 6.18.65-1+rpt1 headers on 2026-12-10.
func TestUAPIRequests(t *testing.T) {
	requests := map[string][2]uintptr{
		"SET_CLIENT_CAP":    {ioSetClientCap, 0x4010640d},
		"SET_MASTER":        {ioSetMaster, 0x641e},
		"DROP_MASTER":       {ioDropMaster, 0x641f},
		"GETRESOURCES":      {ioGetResources, 0xc04064a0},
		"GETENCODER":        {ioGetEncoder, 0xc01464a6},
		"GETCONNECTOR":      {ioGetConnector, 0xc05064a7},
		"GETPROPERTY":       {ioGetProperty, 0xc04064aa},
		"GETPROPBLOB":       {ioGetBlob, 0xc01064ac},
		"RMFB":              {ioRemoveFB, 0xc00464af},
		"CREATE_DUMB":       {ioCreateDumb, 0xc02064b2},
		"MAP_DUMB":          {ioMapDumb, 0xc01064b3},
		"DESTROY_DUMB":      {ioDestroyDumb, 0xc00464b4},
		"GETPLANERESOURCES": {ioGetPlaneIDs, 0xc01064b5},
		"GETPLANE":          {ioGetPlane, 0xc02064b6},
		"ADDFB2":            {ioAddFB, 0xc06864b8},
		"OBJ_GETPROPERTIES": {ioGetProperties, 0xc02064b9},
		"ATOMIC":            {ioAtomic, 0xc03864bc},
		"CREATEPROPBLOB":    {ioCreateBlob, 0xc01064bd},
		"DESTROYPROPBLOB":   {ioDestroyBlob, 0xc00464be},
		"modeinfo size":     {unsafe.Sizeof(modeInfo{}), 68},
		"mode name offset":  {unsafe.Offsetof(modeInfo{}.name), 36},
		"modifiers offset":  {unsafe.Offsetof(framebufferInfo{}.modifiers), 72},
		"connection offset": {unsafe.Offsetof(connectorInfo{}.connection), 60},
	}
	for name, pair := range requests {
		if pair[0] != pair[1] {
			t.Errorf("%s: got %#x, want %#x", name, pair[0], pair[1])
		}
	}
}

func TestMenuModesAndViewport(t *testing.T) {
	modes := []modeInfo{
		{width: 3840, height: 2160, refresh: 30, kind: modePreferred},
		{width: 1920, height: 1080, refresh: 60},
		{width: 3840, height: 2160, refresh: 60, flags: modeInterlace},
		{width: 3840, height: 2160, refresh: 60},
		{width: 7680, height: 4320, refresh: 60},
		{width: 4096, height: 2160, refresh: 30},
	}
	got := menuModes(modes)
	if len(got) != 4 || got[0] != modes[3] || got[1] != modes[0] || got[2] != modes[5] || got[3] != modes[1] {
		t.Fatalf("unexpected menu mode order: %v", got)
	}
	for _, test := range []struct {
		w, h uint16
		want image.Rectangle
	}{
		{3840, 2160, image.Rect(0, 0, 3840, 2160)},
		{4096, 2160, image.Rect(128, 0, 3968, 2160)},
		{1280, 1024, image.Rect(0, 152, 1280, 872)},
	} {
		if got := destination(modeInfo{width: test.w, height: test.h}); got != test.want {
			t.Errorf("%dx%d viewport: got %v, want %v", test.w, test.h, got, test.want)
		}
	}
}
