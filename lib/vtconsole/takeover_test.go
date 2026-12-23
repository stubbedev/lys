package vtconsole

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestATakeoverIsDeferredWhileAFramebufferHasNoConsole(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		framebuffers []string
		consoles     []string
		want         bool
	}{
		{"deferred", []string{"fb0", "fbcon"}, []string{"(S) dummy device"}, true},
		{"taken over", []string{"fb0", "fbcon"}, []string{"(S) dummy device", "(M) frame buffer device"}, false},
		{"no framebuffer to take over with", []string{"fbcon"}, []string{"(S) dummy device"}, false},
		{"a kernel without the console", []string{"fb0"}, []string{"(S) dummy device"}, false},
		{"a kernel without framebuffers", nil, []string{"(S) dummy device"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			class := Class{Consoles: filepath.Join(root, "vtconsole"), Framebuffers: filepath.Join(root, "graphics")}
			for i, name := range tc.consoles {
				vtConsole(t, class.Consoles, fmt.Sprintf("vtcon%d", i), name, "1")
			}
			for _, name := range tc.framebuffers {
				if err := os.MkdirAll(filepath.Join(class.Framebuffers, name), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := class.TakeoverDeferred(); err != nil || got != tc.want {
				t.Errorf("deferred = %v with %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestADeferralThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	class := Class{Consoles: filepath.Join(root, "vtconsole"), Framebuffers: filepath.Join(root, "graphics")}
	for _, dir := range []string{filepath.Join(class.Consoles, "vtcon0"), filepath.Join(class.Framebuffers, "fbcon"), filepath.Join(class.Framebuffers, "fb0")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := class.TakeoverDeferred(); got || err == nil || !strings.Contains(err.Error(), "read the name of") {
		t.Errorf("deferred = %v with %v, want an error naming the console that could not be read", got, err)
	}
}

type fakeVT struct {
	mode  Mode
	calls []string
	fail  string
}

func (f *fakeVT) call(what string) error {
	f.calls = append(f.calls, what)
	if what == f.fail {
		return errors.New("input/output error")
	}
	return nil
}

func (f *fakeVT) Write(b []byte) (int, error) { return len(b), f.call(fmt.Sprintf("write %q", b)) }
func (f *fakeVT) Mode() (Mode, error)         { return f.mode, f.call("read the mode") }
func (f *fakeVT) SetMode(m Mode) error        { return f.call(fmt.Sprintf("mode %d", m)) }

func TestTakingOverShowsTextAndLeavesTheVTAsItWas(t *testing.T) {
	t.Parallel()
	const write, erase = `write "."`, `write "\r\x1b[K"`
	for _, tc := range []struct {
		name string
		vt   fakeVT
		want []string
	}{
		{"under a compositor", fakeVT{mode: GraphicsMode}, []string{"read the mode", write, "mode 0", "mode 1", erase}},
		{"on a VT that shows text", fakeVT{mode: TextMode}, []string{"read the mode", write, "mode 0", "mode 0", erase}},
		{"text cannot be shown", fakeVT{mode: GraphicsMode, fail: "mode 0"}, []string{"read the mode", write, "mode 0", "mode 1", erase}},
		{"text cannot be written", fakeVT{mode: GraphicsMode, fail: write}, []string{"read the mode", write}},
		{"the mode is unknown", fakeVT{mode: GraphicsMode, fail: "read the mode"}, []string{"read the mode"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := TakeOver(&tc.vt)
			if !slices.Equal(tc.vt.calls, tc.want) {
				t.Errorf("calls %q, want %q", tc.vt.calls, tc.want)
			}
			if (err != nil) != (tc.vt.fail != "") {
				t.Errorf("error %v with %q failing", err, tc.vt.fail)
			}
		})
	}
}
