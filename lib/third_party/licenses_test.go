package thirdparty_test

import (
	"bytes"
	"os/exec"
	"testing"

	"github.com/stubbedev/lys/lib/srcroot"
)

// Every copy here has its licence in packaging/licenses.json, and every
// package that links it carries that licence: ci/licenses -check, run
// where a copy is added or changed.
func TestEveryCopysLicenceTravelsWithThePackagesThatLinkIt(t *testing.T) {
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the go tool runs the licence check: %v", err)
	}
	check := exec.Command(gobin, "run", "./ci/licenses", "-check")
	check.Dir = root
	var out bytes.Buffer
	check.Stdout, check.Stderr = &out, &out
	if err := check.Run(); err != nil {
		t.Fatalf("ci/licenses -check: %v\n%s", err, out.Bytes())
	}
}
