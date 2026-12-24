package screen

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/login/internal/fprint"
)

type fingerprintStep struct {
	words     string
	scanned   bool
	listening bool
}

var fingerprintSteps = [...]fingerprintStep{
	fprint.Match:     {scanned: true},
	fprint.NoMatch:   {words: "lock-fingerprint-no-match", scanned: true},
	fprint.Retry:     {words: "lock-fingerprint-retry", scanned: true},
	fprint.Listening: {listening: true},
	fprint.Stopped:   {},
}

func FingerprintMessage(r fprint.Result) string {
	words := fingerprintSteps[r].words
	if words == "" {
		return ""
	}
	return shelllocale.T(words)
}

type FingerprintReader struct {
	listening, password bool
	show                func()
}

func NewFingerprintReader(show func()) *FingerprintReader {
	return &FingerprintReader{show: show}
}

func (f *FingerprintReader) Shown() bool { return f.listening && !f.password }

func (f *FingerprintReader) Follow(r fprint.Result) (scanned bool) {
	step := fingerprintSteps[r]
	if !step.scanned {
		f.listen(step.listening)
	}
	return step.scanned
}

func (f *FingerprintReader) Stop() { f.listen(false) }

func (f *FingerprintReader) ChoosePassword() {
	f.password = true
	f.show()
}

func (f *FingerprintReader) Reset() {
	f.listening, f.password = false, false
}

func (f *FingerprintReader) listen(on bool) {
	if f.listening == on {
		return
	}
	f.listening = on
	f.show()
}
