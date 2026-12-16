# AC-3 and E-AC-3 decoder for lys-lib

A pure-Go AC-3 and E-AC-3 decoder (MIT; NOTICE) with tables from ATSC
A/52:2018 and structure guided by the MIT-licensed oxideav-ac3 reference.
It is carried as a package of the lys-lib module and imported as
`github.com/stubbedev/lys/lib/third_party/ac3`. `ui/media` uses it for
QuickTime `ac-3` and `ec-3` sound entries.
