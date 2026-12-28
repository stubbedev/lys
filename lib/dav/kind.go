package dav

import (
	"encoding/xml"

	"github.com/stubbedev/lys/lib/mediatype"
)

// Kind is what a collection holds.
type Kind uint8

// The kinds of collections.
const (
	Calendars Kind = iota
	AddressBooks
)

// kinds is how each Kind is spoken of on the wire.
var kinds = [...]struct {
	name        string
	service     string
	wellKnown   string
	collection  xml.Name
	home        xml.Name
	description xml.Name
	maxSize     xml.Name
	multiget    xml.Name
	data        xml.Name
	contentType string
}{
	Calendars: {
		name: "calendars", service: "caldavs", wellKnown: "/.well-known/caldav",
		collection: ElemCalendar, home: PropCalendarHome, description: PropCalendarDescription, maxSize: PropCalendarMaxSize,
		multiget: ElemCalendarMultiget, data: PropCalendarData, contentType: mediatype.Calendar,
	},
	AddressBooks: {
		name: "address books", service: "carddavs", wellKnown: "/.well-known/carddav",
		collection: ElemAddressBook, home: PropAddressBookHome, description: PropAddressBookDescription, maxSize: PropAddressBookMaxSize,
		multiget: ElemAddressBookMultiget, data: PropAddressData, contentType: mediatype.VCard,
	},
}

// String is the kind in words.
func (k Kind) String() string { return kinds[k].name }

// ContentType is the media type of the items of a collection of kind k.
func (k Kind) ContentType() string { return kinds[k].contentType }

// ResourceType is what marks a collection of kind k.
func (k Kind) ResourceType() xml.Name { return kinds[k].collection }

// Multiget is the report that reads several items of a collection of
// kind k.
func (k Kind) Multiget() xml.Name { return kinds[k].multiget }

// Data is the property that holds an item of kind k.
func (k Kind) Data() xml.Name { return kinds[k].data }

// WellKnown is the path that leads to the collections of kind k on a
// server (RFC 6764 section 5).
func (k Kind) WellKnown() string { return kinds[k].wellKnown }

// Service is the service of kind k that DNS names the servers of a
// domain for (RFC 6764 section 3).
func (k Kind) Service() string { return kinds[k].service }
