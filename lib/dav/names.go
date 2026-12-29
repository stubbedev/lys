package dav

import "encoding/xml"

// The XML namespaces of WebDAV, CalDAV, CardDAV, and of the properties
// calendar servers took over from Apple's.
const (
	NamespaceDAV            = "DAV:"
	NamespaceCalDAV         = "urn:ietf:params:xml:ns:caldav"
	NamespaceCardDAV        = "urn:ietf:params:xml:ns:carddav"
	NamespaceCalendarServer = "http://calendarserver.org/ns/"
	NamespaceApple          = "http://apple.com/ns/ical/"
)

// The methods WebDAV, CalDAV and extended MKCOL add to HTTP's.
const (
	MethodPropfind   = "PROPFIND"
	MethodProppatch  = "PROPPATCH"
	MethodReport     = "REPORT"
	MethodMkcol      = "MKCOL"
	MethodMkcalendar = "MKCALENDAR"
	MethodMove       = "MOVE"
)

// The headers WebDAV adds to HTTP's, and those of conditional requests.
const (
	HeaderDepth       = "Depth"
	HeaderDestination = "Destination"
	HeaderOverwrite   = "Overwrite"
	HeaderETag        = "ETag"
	HeaderIfMatch     = "If-Match"
	headerDAV         = "DAV"
	HeaderIfNoneMatch = "If-None-Match"
)

// The properties of resources.
var (
	PropResourceType  = xml.Name{Space: NamespaceDAV, Local: "resourcetype"}
	PropDisplayName   = xml.Name{Space: NamespaceDAV, Local: "displayname"}
	PropLength        = xml.Name{Space: NamespaceDAV, Local: "getcontentlength"}
	PropModified      = xml.Name{Space: NamespaceDAV, Local: "getlastmodified"}
	PropContentType   = xml.Name{Space: NamespaceDAV, Local: "getcontenttype"}
	PropETag          = xml.Name{Space: NamespaceDAV, Local: "getetag"}
	PropSyncToken     = xml.Name{Space: NamespaceDAV, Local: "sync-token"}
	PropReports       = xml.Name{Space: NamespaceDAV, Local: "supported-report-set"}
	PropPrivileges    = xml.Name{Space: NamespaceDAV, Local: "current-user-privilege-set"}
	PropUserPrincipal = xml.Name{Space: NamespaceDAV, Local: "current-user-principal"}
	PropPrincipalURL  = xml.Name{Space: NamespaceDAV, Local: "principal-URL"}
	PropCTag          = xml.Name{Space: NamespaceCalendarServer, Local: "getctag"}
	PropColor         = xml.Name{Space: NamespaceApple, Local: "calendar-color"}
	PropOrder         = xml.Name{Space: NamespaceApple, Local: "calendar-order"}

	PropCalendarHome        = xml.Name{Space: NamespaceCalDAV, Local: "calendar-home-set"}
	PropCalendarDescription = xml.Name{Space: NamespaceCalDAV, Local: "calendar-description"}
	PropCalendarMaxSize     = xml.Name{Space: NamespaceCalDAV, Local: "max-resource-size"}
	PropCalendarData        = xml.Name{Space: NamespaceCalDAV, Local: "calendar-data"}
	PropComponents          = xml.Name{Space: NamespaceCalDAV, Local: "supported-calendar-component-set"}
	PropUserAddresses       = xml.Name{Space: NamespaceCalDAV, Local: "calendar-user-address-set"}
	PropInbox               = xml.Name{Space: NamespaceCalDAV, Local: "schedule-inbox-URL"}
	PropOutbox              = xml.Name{Space: NamespaceCalDAV, Local: "schedule-outbox-URL"}

	PropAddressBookHome        = xml.Name{Space: NamespaceCardDAV, Local: "addressbook-home-set"}
	PropAddressBookDescription = xml.Name{Space: NamespaceCardDAV, Local: "addressbook-description"}
	PropAddressBookMaxSize     = xml.Name{Space: NamespaceCardDAV, Local: "max-resource-size"}
	PropAddressData            = xml.Name{Space: NamespaceCardDAV, Local: "address-data"}
)

// The resource types and the other elements requests and answers are
// made of.
var (
	ElemCollection      = xml.Name{Space: NamespaceDAV, Local: "collection"}
	ElemPrincipal       = xml.Name{Space: NamespaceDAV, Local: "principal"}
	ElemUnauthenticated = xml.Name{Space: NamespaceDAV, Local: "unauthenticated"}
	ElemHref            = xml.Name{Space: NamespaceDAV, Local: "href"}
	ElemProp            = xml.Name{Space: NamespaceDAV, Local: "prop"}
	ElemSet             = xml.Name{Space: NamespaceDAV, Local: "set"}
	ElemPropfind        = xml.Name{Space: NamespaceDAV, Local: "propfind"}
	ElemPropertyUpdate  = xml.Name{Space: NamespaceDAV, Local: "propertyupdate"}
	ElemMkcol           = xml.Name{Space: NamespaceDAV, Local: "mkcol"}
	ElemMultistatus     = xml.Name{Space: NamespaceDAV, Local: "multistatus"}
	ElemResponse        = xml.Name{Space: NamespaceDAV, Local: "response"}
	ElemPropstat        = xml.Name{Space: NamespaceDAV, Local: "propstat"}
	ElemStatus          = xml.Name{Space: NamespaceDAV, Local: "status"}
	ElemError           = xml.Name{Space: NamespaceDAV, Local: "error"}
	ElemSyncCollection  = xml.Name{Space: NamespaceDAV, Local: "sync-collection"}
	ElemSyncLevel       = xml.Name{Space: NamespaceDAV, Local: "sync-level"}
	ElemReportSupported = xml.Name{Space: NamespaceDAV, Local: "supported-report"}
	ElemReport          = xml.Name{Space: NamespaceDAV, Local: "report"}
	ElemPrivilege       = xml.Name{Space: NamespaceDAV, Local: "privilege"}
	ElemMayAll          = xml.Name{Space: NamespaceDAV, Local: "all"}
	ElemMayRead         = xml.Name{Space: NamespaceDAV, Local: "read"}
	ElemMayWrite        = xml.Name{Space: NamespaceDAV, Local: "write"}
	ElemMayWriteContent = xml.Name{Space: NamespaceDAV, Local: "write-content"}
	ElemMayBind         = xml.Name{Space: NamespaceDAV, Local: "bind"}

	ElemCalendar         = xml.Name{Space: NamespaceCalDAV, Local: "calendar"}
	ElemComponent        = xml.Name{Space: NamespaceCalDAV, Local: "comp"}
	ElemMkcalendar       = xml.Name{Space: NamespaceCalDAV, Local: "mkcalendar"}
	ElemCalendarMultiget = xml.Name{Space: NamespaceCalDAV, Local: "calendar-multiget"}
	ElemFreeBusy         = xml.Name{Space: NamespaceCalDAV, Local: "free-busy-query"}
	ElemTimeRange        = xml.Name{Space: NamespaceCalDAV, Local: "time-range"}
	ElemScheduleAnswer   = xml.Name{Space: NamespaceCalDAV, Local: "schedule-response"}
	ElemScheduleResponse = xml.Name{Space: NamespaceCalDAV, Local: "response"}
	ElemRecipient        = xml.Name{Space: NamespaceCalDAV, Local: "recipient"}
	ElemRequestStatus    = xml.Name{Space: NamespaceCalDAV, Local: "request-status"}

	ElemAddressBook         = xml.Name{Space: NamespaceCardDAV, Local: "addressbook"}
	ElemAddressBookMultiget = xml.Name{Space: NamespaceCardDAV, Local: "addressbook-multiget"}
	ElemAddressBookQuery    = xml.Name{Space: NamespaceCardDAV, Local: "addressbook-query"}
)

// ConditionSyncToken is the precondition a server answers that it no
// longer knows the token it was sent with.
var ConditionSyncToken = xml.Name{Space: NamespaceDAV, Local: "valid-sync-token"}

// ConditionMatches is the precondition a server answers a report with
// that found more than it lists.
var ConditionMatches = xml.Name{Space: NamespaceDAV, Local: "number-of-matches-within-limits"}
