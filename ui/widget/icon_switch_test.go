package widget

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
)

const testLevelsSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='low mid high' gpa:state='mid' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M2 3h12' fill='none' stroke='black' stroke-width='2' gpa:states='low'/>
  <path d='M2 8h12' fill='none' stroke='black' stroke-width='2' gpa:states='mid'/>
  <path d='M2 13h12' fill='none' stroke='black' stroke-width='2' gpa:states='high'/>
</svg>`

func statefulIconTheme(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "wstates", "symbolic", "status")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(root, "wstates", "index.theme"): "[Icon Theme]\nName=W States\nDirectories=symbolic/status\n\n[symbolic/status]\nSize=16\nType=Scalable\nMinSize=8\nMaxSize=512\n",
		filepath.Join(dir, "toggle-symbolic.svg"):     testStatefulSVG,
		filepath.Join(dir, "levels-symbolic.svg"):     testLevelsSVG,
	}
	for path, data := range files {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	def := icons.Default()
	def.SetSearchPaths([]string{root})
	def.SetTheme("wstates")
	t.Cleanup(func() {
		def.SetSearchPaths(nil)
		def.SetTheme("hicolor")
	})
}

func TestAnIconSwitchedToAnotherStatefulIconStartsInItsInitialState(t *testing.T) {
	statefulIconTheme(t)
	w := NewThemeIcon("toggle-symbolic", 16)
	hostPinned(t, w)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	w.SetIconState("on")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.Err() != nil || w.play.player == nil || w.play.player.State() != 1 {
		t.Fatalf("the toggle did not reach its state on (err %v)", w.Err())
	}
	w.SetThemeName("levels-symbolic")
	got, _ := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if err := w.Err(); err != nil {
		t.Fatalf("switched to an icon without the state on: %v", err)
	}
	if got := w.InitialIconState(); got != "mid" {
		t.Fatalf("the switched icon's initial state = %q, want mid", got)
	}
	if w.play.player == nil || w.play.player.State() != 1 {
		t.Fatalf("the switched icon is not in its initial state mid")
	}
	want, _ := paintIcon(NewThemeIcon("levels-symbolic", 16), 16, render.DeviceScale{Num: 1, Denom: 1})
	if !bytes.Equal(got, want) {
		t.Error("the switched icon draws otherwise than a fresh one in its initial state")
	}
	w.SetIconState("high")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.Err() != nil || w.play.player.State() != 2 {
		t.Errorf("the switched icon does not take its own state high (err %v)", w.Err())
	}
}

func TestAnIconSetToItsOwnNameKeepsItsState(t *testing.T) {
	statefulIconTheme(t)
	w := NewThemeIcon("levels-symbolic", 16)
	hostPinned(t, w)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	w.SetIconState("high")
	w.SetThemeName("levels-symbolic")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.Err() != nil || w.play.player == nil || w.play.player.State() != 2 {
		t.Fatalf("setting the icon's own name moved it off its state high (err %v)", w.Err())
	}
}
