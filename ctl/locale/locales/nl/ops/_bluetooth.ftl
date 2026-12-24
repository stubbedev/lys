### lysctl bluetooth

bluetooth-summary = De bluetooth-adapter en de apparaten in de buurt
bluetooth-connected = verbonden
bluetooth-paired = gekoppeld
bluetooth-new = nieuw
bluetooth-scanning = zoekt
bluetooth-label-battery = Batterij
bluetooth-label-trusted = Vertrouwd
bluetooth-label-signal = Signaal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Verbonden
bluetooth-label-discoverable = Zichtbaar
bluetooth-label-scanning = Zoekt
bluetooth-param-device = De naam of het adres van een apparaat, zoals list ze toont
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, dat geen naam opgeeft ({ $details })
bluetooth-identity-renamed = { $name }, dat zichzelf { $itself } noemt ({ $details })
bluetooth-error-no-device = geen apparaat heet { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } apparaten heten { $name }; geef er een aan met zijn adres
    }
bluetooth-error-no-adapter = deze computer heeft geen bluetooth-adapter
bluetooth-error-off = hij staat uit; bluetooth power zet hem aan
bluetooth-error-gone = het apparaat { $address } is er niet meer

## status
bluetooth-status = De adapter tonen en wat ermee verbonden is

## watch
bluetooth-watch = De status nu en bij elke wijziging tonen

## power
bluetooth-power = Tonen of bluetooth aan staat, of het aan- of uitzetten
bluetooth-power-help = Zonder STATE wordt de stand getoond.
bluetooth-power-state = Aan- of uitzetten, of tussen beide wisselen

## discoverable
bluetooth-discoverable = Tonen of instellen of andere apparaten deze computer kunnen vinden
bluetooth-discoverable-help = Zonder STATE wordt het getoond. De adapter zet het na een tijdje zelf uit.
bluetooth-discoverable-state = Ze hem laten vinden of niet, of tussen beide wisselen

## name
bluetooth-name = De naam tonen of instellen die andere apparaten zien
bluetooth-name-help = Zonder NAME wordt de naam getoond.
bluetooth-name-name = Hoe deze computer moet heten

## list
bluetooth-list = De apparaten tonen en de verbonden apparaten markeren
bluetooth-list-help = De apparaten zijn de gekoppelde en de onlangs gehoorde; scan zoekt naar meer.
bluetooth-list-empty = Er zijn geen apparaten.

## scan
bluetooth-scan = Naar apparaten zoeken en ze tonen
bluetooth-scan-help = Een apparaat meldt zich alleen zolang het aan staat en klaar is om te koppelen.
bluetooth-scan-for = Hoe lang er gezocht wordt, hoogstens { $longest }
bluetooth-scan-empty = Er is geen apparaat gehoord.
bluetooth-error-scan-time = { $time } is geen zoektijd; die is hoogstens { $longest }

## show
bluetooth-show = Een apparaat tonen, met zijn batterij en signaal

## connect
bluetooth-connect = Een apparaat verbinden en een nieuw apparaat eerst koppelen
bluetooth-connect-help = De desktop vraagt om de code als het koppelen er een nodig heeft. Een apparaat dat nooit gekoppeld is, moet klaar zijn om te koppelen en vlak daarvoor door scan gehoord zijn.
bluetooth-consent-connect = { $device } verbinden? Het is gekoppeld, maar niet vertrouwd.
bluetooth-consent-pair = Koppelen met { $device }? Daarna verbindt het zonder te vragen, en een toetsenbord of muis bedient deze computer.

## disconnect
bluetooth-disconnect = Een apparaat loskoppelen; het blijft gekoppeld

## forget
bluetooth-forget = Een apparaat en zijn koppeling verwijderen
bluetooth-forget-help = Om het apparaat weer te gebruiken, moet het opnieuw gekoppeld worden.
bluetooth-forget-confirm = { $device } en zijn koppeling vergeten?
bluetooth-forgot = { $device } vergeten

## trust
bluetooth-trust = Tonen of instellen of een apparaat zonder te vragen verbindt
bluetooth-trust-help = Zonder STATE wordt het getoond.
bluetooth-trust-state = Het vertrouwen of niet, of tussen beide wisselen

## rename
bluetooth-rename = Een apparaat een eigen naam geven
bluetooth-rename-name = Hoe het moet heten
