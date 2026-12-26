package annotations

import (
	"math"
	"testing"

	"github.com/juruen/rmapi/encoding/rm"
)

// TestHighlightRGBIgnoresRGBAForPaletteColor checks that a palette highlight
// colour wins over color_rgba. A HighlightGreen highlight has been seen carrying
// color_rgba 0xFF000000 (opaque black); only HighlightDynamic takes its colour
// from RGBA.
func TestHighlightRGBIgnoresRGBAForPaletteColor(t *testing.T) {
	placeholder := &[4]uint8{0, 0, 0, 255}

	r, g, b := highlightRGB(rm.HighlightGreen, placeholder)
	wr, wg, wb := highlightRGB(rm.HighlightGreen, nil)

	if math.Abs(r-wr) > 1e-9 || math.Abs(g-wg) > 1e-9 || math.Abs(b-wb) > 1e-9 {
		t.Errorf("HighlightGreen with placeholder RGBA: got (%v, %v, %v); want (%v, %v, %v)", r, g, b, wr, wg, wb)
	}
}
