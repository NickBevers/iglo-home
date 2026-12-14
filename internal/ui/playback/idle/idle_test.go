package idle

import (
	"strings"
	"testing"
)

func TestIdleCoverage(t *testing.T) {
	for percent, alpha := range map[int]string{25: "40", 48: "7A", 72: "B8", 0: "00"} {
		cover := Dim(percent)
		if !strings.Contains(cover, `\1a&H`+alpha+"&") || !strings.Contains(cover, "1920 1080") {
			t.Errorf("wrong cover at %d percent: %s", percent, cover)
		}
	}
	if !strings.HasPrefix(Deep(0), Dim(0)) || Deep(0) == Deep(1) {
		t.Error("deep idle should hide the whole frame and move its mark")
	}
}
