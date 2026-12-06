package unorm

import (
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestMulIsTheNearestProduct(t *testing.T) {
	for a := range 256 {
		for b := range 256 {
			want := uint8(math.Round(float64(a) * float64(b) / 255))
			if got := Mul(uint8(a), uint8(b)); got != want {
				t.Fatalf("Mul(%d, %d) = %d, want %d", a, b, got, want)
			}
		}
	}
}
