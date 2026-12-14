## Quick Look: the preview of a file
preview-kind-folder = Folder
preview-kind-file = File
preview-kind-typed = { $type } file
preview-folder-items = { $count ->
    [one] { $shown } item
   *[other] { $shown } items
}
preview-folder-items-capped = { $shown }+ items
preview-size-at-least = at least { $size }
preview-open = Open
preview-failed-unreadable = This file cannot be read.
preview-failed-undecodable = This file cannot be shown: it is damaged or in a format that cannot be read.
preview-failed-too-large = This picture is too large to preview.
preview-failed-model-too-large = This 3D model is too large to preview.
preview-failed-unsupported = This video cannot be played: its format or codec is not supported.
preview-failed-unplayable = This sound cannot be played.
preview-document-damaged = The document is damaged and cannot be shown.
preview-document-encrypted = The document is protected with a password.
preview-document-too-large = The page is too large to show.
preview-document-timeout = The page took too long to show.
preview-document-unsupported = This kind of document cannot be shown.
preview-document-failed = The document could not be shown.
preview-archive-name = Name
preview-archive-size = Size
preview-archive-modified = Modified
preview-font-sample = The quick brown fox jumps over the lazy dog
preview-font-styles-more = Only the first { $shown } styles of this font are shown.
preview-font-damaged = The font is damaged and cannot be shown.
preview-font-too-large = The font is too large to show.
preview-font-timeout = The font took too long to show.
preview-font-unsupported = This kind of font cannot be shown.
preview-font-failed = The font could not be shown.
preview-table-rows = { $count ->
    [one] { $shown } row
   *[other] { $shown } rows
}
preview-table-rows-capped = { $shown }+ rows
preview-text-more = Only the first { $size } of this file are shown.
preview-find = Find in Document
preview-find-placeholder = Find
preview-find-previous = Previous Match
preview-find-next = Next Match
preview-find-close = Close Find
preview-find-searching = Searching…
preview-find-none = Not found
preview-find-match = { $match } of { $matches }
preview-link-page = Page { $page }
preview-page-of = { $page } of { $pages }
preview-pages-damaged = The pages after this one are damaged and cannot be shown.
preview-slides = Slides
preview-attachment-failed = Cannot open the attachment “{ $name }”.
preview-attachments = Attachments
preview-attachment-show = Show { $name }
preview-mail-from = From:
preview-mail-to = To:
preview-mail-cc = Cc:
preview-mail-subject = Subject:
preview-mail-date = Date:
preview-event-when = When:
preview-event-location = Location:
preview-event-repeats = Repeats:
preview-event-organizer = Organizer:
preview-event-attendees = Attendees:
preview-repeat-daily = { $interval ->
    [one] Every day
   *[other] Every { $interval } days
}
preview-repeat-weekly = { $interval ->
    [one] Every week
   *[other] Every { $interval } weeks
}
preview-repeat-monthly = { $interval ->
    [one] Every month
   *[other] Every { $interval } months
}
preview-repeat-yearly = { $interval ->
    [one] Every year
   *[other] Every { $interval } years
}
preview-repeat-on-days = on { $days }
preview-repeat-on-day = on day { $day }
preview-repeat-on-nth = { $nth ->
    [first] on the first { $weekday }
    [second] on the second { $weekday }
    [third] on the third { $weekday }
    [fourth] on the fourth { $weekday }
    [fifth] on the fifth { $weekday }
   *[last] on the last { $weekday }
}
preview-repeat-times = { $count ->
    [one] once
   *[other] { $count } times
}
preview-repeat-until = until { $date }
preview-repeat-custom = On a custom schedule
preview-contact-phone = Phone:
preview-contact-mobile = Mobile:
preview-contact-fax = Fax:
preview-contact-email = Email:
preview-contact-address = Address:
preview-contact-website = Website:
preview-contact-birthday = Birthday:
preview-place-home = home
preview-place-work = work
preview-cert-subject = Subject Name:
preview-cert-issuer = Issuer Name:
preview-cert-serial = Serial Number:
preview-cert-version = Version:
preview-cert-signature = Signature Algorithm:
preview-cert-not-before = Not Valid Before:
preview-cert-not-after = Not Valid After:
preview-cert-public-key = Public Key:
preview-cert-key-usage = Key Usage:
preview-cert-ext-key-usage = Extended Key Usage:
preview-cert-alt-names = Alternative Names:
preview-cert-authority = Certificate Authority:
preview-cert-sha256 = SHA-256 Fingerprint:
preview-cert-sha1 = SHA-1 Fingerprint:
preview-cert-private-key = Private key
preview-cert-request = Certificate request
preview-cert-protected = Protected by a password
preview-yes = Yes
preview-no = No
preview-cert-status = Status:
preview-cert-valid = Valid
preview-cert-expired = Expired
preview-cert-not-yet-valid = Not yet valid
