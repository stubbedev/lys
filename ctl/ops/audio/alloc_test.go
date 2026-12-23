package audio

import (
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAVolumeKeyAllocatesLittle(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	press := func() { clitest.Run(noun(clitest.Service[sound](newFakeSound())), "audio", "volume", "+5") }
	const mallocs, bytes = 260, 31 << 10
	if got := testbuild.AllocatedAfter(press, press); got.Mallocs > mallocs || got.Bytes > bytes {
		t.Errorf("reading and running the command allocated %d times and %d bytes, want at most %d and %d", got.Mallocs, got.Bytes, mallocs, bytes)
	}
}
