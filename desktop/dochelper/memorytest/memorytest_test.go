package memorytest_test

import (
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/memorytest"
)

// hog is built as lys-docthumb is, without the Green Tea collector, so
// that past its memory it runs out of memory as lys-docthumb does.
func TestHogIsBuiltAsTheHelperIs(t *testing.T) {
	hog, err := memorytest.Hog()
	if err != nil {
		t.Fatal(err)
	}
	if err := dochelper.CheckBuild(hog); err != nil {
		t.Error(err)
	}
}
