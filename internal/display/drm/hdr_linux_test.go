//go:build linux && (arm64 || amd64)

package drm

import (
	"testing"

	"github.com/NickBevers/iglo-home/internal/display"
)

func TestHDRTransferMetadataAndSinkCapability(t *testing.T) {
	edid := make([]byte, 256)
	edid[126] = 1
	cta := edid[128:]
	copy(cta, []byte{2, 3, 8, 0, 0xe3, 6, 1 << display.HLG, 1})
	if !supportsHDR(edid, display.HLG) || supportsHDR(edid, display.PQ) {
		t.Fatal("HLG capability must be checked independently of PQ")
	}
	cta[6] |= 1 << display.PQ
	if !supportsHDR(edid, display.PQ) || !supportsHDR(edid, display.HLG) {
		t.Fatal("the sink advertises both transfers")
	}
	for signal, want := range map[display.HDRSignal]byte{display.PQ: 2, display.HLG: 3} {
		data := hdrMetadata(signal)
		if len(data) != 32 || data[4] != want || data[5] != 0 {
			t.Fatalf("unexpected type 1 metadata for transfer %d: %v", signal, data)
		}
	}
	if hdrLoader.hlg[0] != 0 || hdrLoader.hlg[4096] != 191 {
		t.Fatal("the loader should put black at zero and white at 75 percent HLG")
	}
}
