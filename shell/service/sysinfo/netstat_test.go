package sysinfo

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestSelectInterface(t *testing.T) {
	totals := map[string]NetTotals{
		"lo":    {Rx: 999999, Tx: 999999},
		"wlan0": {Rx: 100, Tx: 50},
		"eth0":  {Rx: 10, Tx: 20},
	}
	if got, ok := SelectInterface(totals, "auto"); !ok || got != "wlan0" {
		t.Errorf("auto = %q ok=%v, want wlan0", got, ok)
	}
	if got, ok := SelectInterface(totals, "eth0"); !ok || got != "eth0" {
		t.Errorf("exact = %q ok=%v", got, ok)
	}
	if _, ok := SelectInterface(totals, "missing"); ok {
		t.Error("unknown interface matched")
	}
	// Loopback never wins auto even at full traffic.
	onlyLo := map[string]NetTotals{"lo": {Rx: 1, Tx: 1}}
	if _, ok := SelectInterface(onlyLo, "auto"); ok {
		t.Error("loopback won auto")
	}
}

func TestNetRate(t *testing.T) {
	rate, err := NetRate("wlan0", NetTotals{Rx: 1000, Tx: 500}, NetTotals{Rx: 3000, Tx: 1500}, 2)
	if err != nil {
		t.Fatalf("NetRate: %v", err)
	}
	if rate.RxPerSec != 1000 || rate.TxPerSec != 500 {
		t.Errorf("rate = %+v, want 1000/500", rate)
	}
	// A counter reset (reboot) reads as zero traffic, not negative.
	rate, err = NetRate("wlan0", NetTotals{Rx: 5000}, NetTotals{Rx: 10}, 1)
	if err != nil {
		t.Fatalf("reset NetRate: %v", err)
	}
	if rate.RxPerSec != 0 {
		t.Errorf("reset rate = %d, want 0", rate.RxPerSec)
	}
	// No elapsed time is an error, not a divide by zero.
	if _, err := NetRate("wlan0", NetTotals{}, NetTotals{}, 0); err == nil {
		t.Error("zero elapsed: want an error")
	}
}

func fakeNetDev(t *testing.T, body string) Kernel {
	t.Helper()
	k := procOnly(t, "", "")
	path := filepath.Join(k.proc, "net/dev")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestReadNetTotals(t *testing.T) {
	k := fakeNetDev(t, "Inter-|   Receive\n face |bytes    packets\n"+
		"    lo: 100 1 0 0 0 0 0 0 10 2 0 0 0 0 0 0\n"+
		" wlan0:2048 5 0 0 0 0 0 0 4096 6 0 0 0 0 0 0\n"+
		"eth0:1: 7 0 0 0 0 0 0 0 8 0 0 0 0 0 0 0\n"+
		" broken: nope 5 0 0 0 0 0 0 4096 6 0 0 0 0 0 0\n"+
		" badtx: 1 5 0 0 0 0 0 0 nope 6 0 0 0 0 0 0\n"+
		" short: 1 2 3\n")
	totals, err := k.NetReader().Read()
	if err != nil {
		t.Fatalf("read the totals: %v", err)
	}
	want := map[string]NetTotals{
		"lo":     {Rx: 100, Tx: 10},
		"wlan0":  {Rx: 2048, Tx: 4096},
		"eth0:1": {Rx: 7, Tx: 8},
	}
	if !maps.Equal(totals, want) {
		t.Errorf("totals = %+v, want %+v; a line that does not parse skips its interface", totals, want)
	}
}

func TestReadNetTotalsWithoutTheFile(t *testing.T) {
	if _, err := procOnly(t, "", "").NetReader().Read(); err == nil {
		t.Error("missing net/dev: want an error")
	}
}

func TestParseNetDevCountersDoesNotAllocate(t *testing.T) {
	line := []byte(" 2048 5 0 0 0 0 0 0 4096 6 0 0 0 0 0 0")
	if got := testbuild.AllocsPerRun(100, func() {
		if totals, ok := parseNetDevCounters(line); !ok || totals.Tx != 4096 {
			t.Fatal(totals, ok)
		}
	}); got != 0 {
		t.Errorf("%v allocations per line", got)
	}
}
