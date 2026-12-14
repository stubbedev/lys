package body

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/mail/imapsync/imaptest"
)

func BenchmarkShow(b *testing.B) {
	raw := imaptest.Newsletter()
	for b.Loop() {
		if _, err := Show(raw, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParserDisplay(b *testing.B) {
	p, err := NewParser(helperPath, DefaultMemory, DefaultTimeout)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(p.Close)
	ctx, raw := context.Background(), imaptest.Newsletter()
	for b.Loop() {
		if _, err := p.Display(ctx, raw, nil); err != nil {
			b.Fatal(err)
		}
	}
}
