package annotations

import (
	"math"
	"testing"

	"github.com/juruen/rmapi/encoding/rm"
	"github.com/unidoc/unipdf/v3/annotator"
	"github.com/unidoc/unipdf/v3/core"
	pdf "github.com/unidoc/unipdf/v3/model"
)

// TestHighlightRectLineCoversRect checks that a highlight rect becomes a line
// annotation whose drawn band covers exactly the rect. unipdf draws a line's
// width on one side (from the line up to line + width), so the line must run
// level along the rect's lower edge.
func TestHighlightRectLineCoversRect(t *testing.T) {
	rect := rm.HighlightRect{X: 10, Y: 100, W: 200, H: 30}
	const pageHeight = 1000.0
	// PDF y grows upward: the rect spans y 870 (bottom) to 900 (top).
	want := []float64{10, 870, 210, 900}

	lineDef := highlightRectLine(rect, 1, 0, pageHeight)
	lineDef.LineColor = pdf.NewPdfColorDeviceRGB(0, 1, 0)
	ann, err := annotator.CreateLineAnnotation(lineDef)
	if err != nil {
		t.Fatal(err)
	}
	arr, ok := core.GetArray(ann.Rect)
	if !ok {
		t.Fatalf("annotation Rect is not an array: %v", ann.Rect)
	}
	got, err := core.GetNumbersAsFloat(arr.Elements())
	if err != nil {
		t.Fatal(err)
	}

	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-6 {
			t.Fatalf("annotation Rect = %v, want %v (line %+v)", got, want, lineDef)
		}
	}
}
