package clipboard

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/app"
)

// claimsOn are the claims made on sel, in order.
func claimsOn(dev *fakeDevice, sel app.Selection) []*fakeClaim {
	var out []*fakeClaim
	for _, c := range dev.claims {
		if c.sel == sel {
			out = append(out, c)
		}
	}
	return out
}

// onlyClaim is the one claim made on the regular selection.
func onlyClaim(t *testing.T, dev *fakeDevice) *fakeClaim {
	t.Helper()
	claims := claimsOn(dev, app.SelectionClipboard)
	if len(claims) != 1 || len(dev.claims) != 1 {
		t.Fatalf("claims %+v, want one on the clipboard", dev.claims)
	}
	return claims[0]
}

func TestAnEmptiedClipboardIsTakenOverWithTheCopy(t *testing.T) {
	for _, tc := range []struct{ mime, data, asked string }{
		{mediatype.UTF8Text, "copied text", "STRING"},
		{mediatype.PNG, "\x89PNG picture", mediatype.PNG},
	} {
		t.Run(tc.mime, func(t *testing.T) {
			c, dev := newTestClipboard(t, nil)
			remember(dev, tc.mime, tc.data)

			dev.announce(nil)
			if len(dev.claims) != 0 {
				t.Fatal("took the clipboard over before the compositor answered a sync")
			}
			dev.sync()

			claim := onlyClaim(t, dev)
			if !claim.live || claim.src.Mimes[0] != tc.mime {
				t.Fatalf("claim %+v, want a live one under %s", claim, tc.mime)
			}
			if got := claim.paste(t, tc.asked); got != tc.data {
				t.Fatalf("the taken-over clipboard pasted %q, want %q", got, tc.data)
			}
			if got := mimesOf(c.history); len(got) != 1 {
				t.Fatalf("entries = %v, want the copy once", got)
			}
		})
	}
}

func TestACopyStillBeingReadIsTakenOverOnceRecorded(t *testing.T) {
	_, dev := newTestClipboard(t, nil)
	offer := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
	dev.announce(offer)

	dev.announce(nil)
	dev.sync()
	if len(dev.claims) != 0 {
		t.Fatal("took the clipboard over before the copy was read")
	}
	offer.finish("late")

	if got := onlyClaim(t, dev).paste(t, mediatype.UTF8Text); got != "late" {
		t.Fatalf("pasted %q", got)
	}
}

func TestACopyAlreadyInTheHistoryIsTakenOverAsThatEntry(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.UTF8Text, "again")
	remember(dev, mediatype.UTF8Text, "other")
	remember(dev, mediatype.UTF8Text, "again")

	dev.announce(nil)
	dev.sync()

	if got := onlyClaim(t, dev).paste(t, mediatype.UTF8Text); got != "again" {
		t.Fatalf("pasted %q", got)
	}
	if got := texts(c.history); !slices.Equal(got, []string{"again", "other"}) {
		t.Fatalf("entries = %v", got)
	}
}

func TestWhatTheHistoryDidNotKeepStaysGone(t *testing.T) {
	cases := map[string]func(c *Clipboard, dev *fakeDevice){
		"a secret": func(_ *Clipboard, dev *fakeDevice) {
			dev.announce(&fakeOffer{mimes: []string{mediatype.UTF8Text, "x-kde-passwordManagerHint"}})
		},
		"a refused read": func(_ *Clipboard, dev *fakeDevice) {
			o := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
			dev.announce(o)
			o.fail(0, app.ErrTransferTooLarge)
		},
		"blank text": func(_ *Clipboard, dev *fakeDevice) {
			remember(dev, mediatype.UTF8Text, "  \n")
		},
		"a forgotten entry": func(c *Clipboard, dev *fakeDevice) {
			remember(dev, mediatype.UTF8Text, "forget me")
			c.Forget(ids(c)[0])
		},
	}
	for name, copyIt := range cases {
		t.Run(name, func(t *testing.T) {
			c, dev := newTestClipboard(t, nil)
			remember(dev, mediatype.UTF8Text, "an older copy")
			copyIt(c, dev)

			dev.announce(nil)
			dev.sync()

			if len(dev.claims) != 0 {
				t.Fatalf("took the clipboard over with %q", dev.claims[0].paste(t, mediatype.UTF8Text))
			}
		})
	}
}

// The selection we hold, cleared by someone else, stays cleared: taking
// it back would undo the clear and answer our own offers forever.
func TestOurOwnSelectionClearedIsNotTakenBack(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.UTF8Text, "one")
	c.Copy(ids(c)[0])
	dev.announce(&fakeOffer{mimes: []string{mediatype.UTF8Text}, own: true})

	dev.claims[0].cancel()
	dev.announce(nil)
	dev.sync()

	if len(dev.claims) != 1 {
		t.Fatalf("%d claims after our own selection was cleared, want the one restore", len(dev.claims))
	}
}

func TestAnOrphanedReadYieldsToTheNextCopy(t *testing.T) {
	_, dev := newTestClipboard(t, nil)
	gone := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
	dev.announce(gone)
	dev.announce(nil)
	next := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
	dev.announce(next)

	gone.finish("gone")
	next.finish("next")
	dev.sync()

	if len(dev.claims) != 0 {
		t.Fatalf("took over the next copy's clipboard with %q", dev.claims[0].paste(t, mediatype.UTF8Text))
	}
}

func TestCopyForPasteClaimsBothSelections(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.PNG, "\x89PNG")
	remember(dev, mediatype.UTF8Text, "newer")

	if !c.CopyForPaste(ids(c)[1]) {
		t.Fatal("CopyForPaste of a remembered entry reported false")
	}

	for _, sel := range []app.Selection{app.SelectionClipboard, app.SelectionPrimary} {
		claims := claimsOn(dev, sel)
		if len(claims) != 1 || !slices.Equal(claims[0].src.Mimes, []string{mediatype.PNG}) {
			t.Fatalf("%s claims %+v", sel, claims)
		}
		if got := claims[0].paste(t, mediatype.PNG); got != "\x89PNG" {
			t.Fatalf("%s pasted %q", sel, got)
		}
	}
	c.Close()
	for _, claim := range dev.claims {
		if !claim.released {
			t.Errorf("Close kept the %s selection", claim.sel)
		}
	}
}

func TestCopyLeavesThePrimarySelectionAlone(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.UTF8Text, "one")

	c.Copy(ids(c)[0])

	if claims := claimsOn(dev, app.SelectionPrimary); len(claims) != 0 {
		t.Fatalf("Copy claimed the primary selection: %+v", claims)
	}
}

func TestCopyForPasteOfAGoneEntryClaimsNothing(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	if c.CopyForPaste(42) {
		t.Error("CopyForPaste of an unknown id reported true")
	}
	if len(dev.claims) != 0 {
		t.Fatalf("claims = %+v", dev.claims)
	}
}

// An owner that lets go of its copy before it sets the next one, as
// Chromium replaces its clipboard source, empties the clipboard for no
// longer than one batch of its requests: the next copy, announced
// before the compositor answers the sync, stays on the clipboard, and
// the history keeps both.
func TestACopyReplacedByItsOwnerIsNotTakenBack(t *testing.T) {
	c, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.UTF8Text, "first")

	dev.announce(nil)
	next := &fakeOffer{mimes: []string{mediatype.UTF8Text}}
	dev.announce(next)
	dev.sync()
	next.finish("second")

	if len(dev.claims) != 0 {
		t.Fatalf("took the clipboard over with %q over the owner's next copy", dev.claims[0].paste(t, mediatype.UTF8Text))
	}
	if got := texts(c.history); !slices.Equal(got, []string{"second", "first"}) {
		t.Fatalf("entries = %v", got)
	}
}

// Without a sync to wait for, an emptied clipboard stays empty rather
// than be taken over blind.
func TestAnEmptiedClipboardStaysEmptyWithoutASync(t *testing.T) {
	_, dev := newTestClipboard(t, nil)
	remember(dev, mediatype.UTF8Text, "copied")
	dev.syncErr = app.ErrDataControlFinished

	dev.announce(nil)
	dev.sync()

	if len(dev.claims) != 0 {
		t.Fatalf("took the clipboard over with %q without a sync", dev.claims[0].paste(t, mediatype.UTF8Text))
	}
}
