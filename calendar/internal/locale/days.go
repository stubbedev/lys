package locale

import (
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n"
)

var occasions = map[contactsapi.Occasion]string{
	contactsapi.Birthday: "calendar-birthday", contactsapi.Anniversary: "calendar-anniversary",
}

// DayName is what a day of somebody is called.
func DayName(t *i18n.Loader, d contactsapi.Day) string {
	return t.Get(occasions[d.Occasion], i18n.Str("name", d.Name))
}
