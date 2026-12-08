package docrender

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/third_party/folio/html"

	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
)

// Options are what a document composes rather than reads, such as a
// message's header labels and date, said in the first of langs the
// shell's catalogues have, English without one, with its times in zone.
func Options(zone *time.Location, langs []i18n.LangID) (html.Options, error) {
	l, err := i18n.Select(i18n.NewAssets(shelllocales.FS), langs)
	if err != nil {
		return html.Options{}, fmt.Errorf("docrender: the languages %v: %w", langs, err)
	}
	return html.Options{Zone: zone, Words: words{l}}, nil
}

// words are folio's words in a loader's language.
type words struct{ l *i18n.Loader }

// fieldMessages are the messages labelling a message's header fields.
var fieldMessages = map[html.Field]string{
	html.FieldFrom:    "preview-mail-from",
	html.FieldTo:      "preview-mail-to",
	html.FieldCc:      "preview-mail-cc",
	html.FieldSubject: "preview-mail-subject",
	html.FieldDate:    "preview-mail-date",
}

func (w words) Field(f html.Field) string {
	id, ok := fieldMessages[f]
	if !ok {
		panic(fmt.Sprintf("docrender: header field %d has no message", f))
	}
	return w.l.Get(id)
}

func (w words) DateTime(t time.Time) string { return w.l.WeekdayDate(t) + " " + w.l.Time(t) }

func (w words) Size(n int) string { return w.l.DecimalByteSize(uint64(max(n, 0))) }
