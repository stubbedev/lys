package vcard

// The names of properties, parameters and values (RFC 2426, RFC 6350), and of
// those Apple's and other address books have besides.
const (
	compCard = "VCARD"

	propUID             = "UID"
	propKind            = "KIND"
	propFullName        = "FN"
	propName            = "N"
	propNickname        = "NICKNAME"
	propOrganization    = "ORG"
	propTitle           = "TITLE"
	propEmail           = "EMAIL"
	propPhone           = "TEL"
	propLink            = "URL"
	propAddress         = "ADR"
	propHandle          = "IMPP"
	propBirthday        = "BDAY"
	propAnniversary     = "ANNIVERSARY"
	propPhoto           = "PHOTO"
	propNote            = "NOTE"
	propMember          = "MEMBER"
	propModified        = "REV"
	propAppleKind       = "X-ADDRESSBOOKSERVER-KIND"
	propAppleMember     = "X-ADDRESSBOOKSERVER-MEMBER"
	propAppleLabel      = "X-ABLABEL"
	propAppleDate       = "X-ABDATE"
	propAppleCountry    = "X-ABADR"
	propXAnniversary    = "X-ANNIVERSARY"
	propEvolutionAnnual = "X-EVOLUTION-ANNIVERSARY"

	paramPreferred = "PREF"
	paramCharset   = "CHARSET"
	paramMediaType = "MEDIATYPE"
	paramService   = "X-SERVICE-TYPE"
	paramSortAs    = "SORT-AS"
	paramLabel     = "LABEL"
	// paramOmitYear names the year that stands for none in a date.
	paramOmitYear = "X-APPLE-OMIT-YEAR"

	valueText          = "text"
	valueURI           = "uri"
	valueURL           = "url"
	valueBinary        = "b"
	valueBase64        = "BASE64"
	charsetUTF8        = "UTF-8"
	valueMostPreferred = "1"
	typePreferred      = "pref"

	// noYear is the year Apple's address book writes for none.
	noYear = 1604
	// appleAnniversary is what labels an X-ABDATE as one.
	appleAnniversary = "Anniversary"
	// appleLabelHead and appleLabelTail are around a label of Apple's own.
	appleLabelHead = "_$!<"
	appleLabelTail = ">!$_"
)
