package client

import (
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// withSignature is text with the signature old swapped for sig: the
// last occurrence of old's, else sig's added at the end.
func withSignature(text richtext.Doc, old, sig string) richtext.Doc {
	before, after := answer.SignatureBlock(old), answer.SignatureBlock(sig)
	if before != "" {
		if out, ok := text.ReplaceLast(before, after); ok {
			return out
		}
	}
	if after == "" {
		return text
	}
	out, _ := text.InsertText(text.End(), text.End(), after, richtext.Style{})
	return out
}

func dateTime(at time.Time, zone *time.Location) string {
	return shelllocale.Desktop().DateTime(at.In(zone))
}

func sentAt(env mailapi.Envelope, zone *time.Location) string {
	return dateTime(time.Unix(env.Date, 0), zone)
}

func answerWords(zone *time.Location) answer.Words {
	t := locale.T()
	return answer.Words{
		Wrote: func(date, name string) string {
			return t.Get("mail-reply-attribution", i18n.Str("date", date), i18n.Str("name", name))
		},
		Forwarded: t.Get("mail-forward-header"),
		Subject:   t.Get("mail-field-subject"),
		Date:      t.Get("mail-field-date"),
		From:      t.Get("mail-field-from"),
		To:        t.Get("mail-field-to"),
		Cc:        t.Get("mail-field-cc"),
		When:      func(at time.Time) string { return dateTime(at, zone) },
	}
}
