package annotations

import (
	"math"
	"testing"

	"github.com/juruen/rmapi/encoding/rm"
	"github.com/unidoc/unipdf/v3/contentstream"
	"github.com/unidoc/unipdf/v3/contentstream/draw"
	"github.com/unidoc/unipdf/v3/core"
)

// TestDrawStrokeSetsStrokingColor checks that each stroke sets its colour with
// RG (the stroking colour operator) before painting with S. rg sets the fill
// colour, which S ignores.
func TestDrawStrokeSetsStrokingColor(t *testing.T) {
	cases := []struct {
		name    string
		color   rm.BrushColor
		r, g, b float64
	}{
		{"black", rm.Black, 0, 0, 0},
		{"white", rm.White, 1, 1, 1},
		{"red", rm.Red, 179.0 / 255, 62.0 / 255, 57.0 / 255},
		{"green2", rm.Green2, 161.0 / 255, 216.0 / 255, 125.0 / 255},
		{"unknown falls back to black", rm.BrushColor(99), 0, 0, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := draw.NewPath().
				AppendPoint(draw.NewPoint(0, 0)).
				AppendPoint(draw.NewPoint(10, 10))
			cc := contentstream.NewContentCreator()

			drawStroke(cc, path, 1.5, tc.color)

			ops := *cc.Operations()
			var operands []string
			for _, op := range ops {
				operands = append(operands, op.Operand)
			}
			want := []string{"w", "RG", "m", "l", "S"}
			if len(operands) != len(want) {
				t.Fatalf("operators = %v, want %v", operands, want)
			}
			for i := range want {
				if operands[i] != want[i] {
					t.Fatalf("operators = %v, want %v", operands, want)
				}
			}

			rgb, err := core.GetNumbersAsFloat(ops[1].Params)
			if err != nil {
				t.Fatal(err)
			}
			want3 := []float64{tc.r, tc.g, tc.b}
			for i := range want3 {
				if math.Abs(rgb[i]-want3[i]) > 1e-6 {
					t.Fatalf("RG = %v, want %v", rgb, want3)
				}
			}
		})
	}
}
