### lysctl bluetooth

bluetooth-summary = Der Bluetooth-Adapter und die Geräte in der Nähe
bluetooth-connected = verbunden
bluetooth-paired = gekoppelt
bluetooth-new = neu
bluetooth-scanning = sucht
bluetooth-label-battery = Akku
bluetooth-label-trusted = Vertrauenswürdig
bluetooth-label-signal = Signal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Verbunden
bluetooth-label-discoverable = Sichtbar
bluetooth-label-scanning = Sucht
bluetooth-param-device = Der Name oder die Adresse eines Geräts, wie list sie anzeigt
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, das keinen eigenen Namen angibt ({ $details })
bluetooth-identity-renamed = { $name }, das sich selbst { $itself } nennt ({ $details })
bluetooth-error-no-device = kein Gerät heißt { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } Geräte heißen { $name }; nennen Sie eines davon über seine Adresse
    }
bluetooth-error-no-adapter = dieser Computer hat keinen Bluetooth-Adapter
bluetooth-error-off = er ist ausgeschaltet; bluetooth power schaltet ihn ein
bluetooth-error-gone = das Gerät { $address } ist nicht mehr da

## status
bluetooth-status = Den Adapter und das Verbundene anzeigen

## watch
bluetooth-watch = Den Status jetzt und bei jeder Änderung ausgeben

## power
bluetooth-power = Ausgeben, ob Bluetooth an ist, oder es ein- oder ausschalten
bluetooth-power-help = Ohne STATE wird der Zustand ausgegeben.
bluetooth-power-state = Ein- oder ausschalten oder zwischen beidem wechseln

## discoverable
bluetooth-discoverable = Ausgeben oder festlegen, ob andere Geräte diesen Computer finden können
bluetooth-discoverable-help = Ohne STATE wird es ausgegeben. Der Adapter schaltet es nach einer Weile von selbst aus.
bluetooth-discoverable-state = Finden lassen oder nicht, oder zwischen beidem wechseln

## name
bluetooth-name = Den Namen ausgeben oder festlegen, den andere Geräte sehen
bluetooth-name-help = Ohne NAME wird der Name ausgegeben.
bluetooth-name-name = Wie dieser Computer heißen soll

## list
bluetooth-list = Die Geräte auflisten und die verbundenen markieren
bluetooth-list-help = Die Geräte sind die gekoppelten und die kürzlich gehörten; scan sucht nach weiteren.
bluetooth-list-empty = Es gibt keine Geräte.

## scan
bluetooth-scan = Nach Geräten suchen und sie auflisten
bluetooth-scan-help = Ein Gerät meldet sich nur, solange es eingeschaltet und bereit zum Koppeln ist.
bluetooth-scan-for = Wie lange gesucht wird, höchstens { $longest }
bluetooth-scan-empty = Es wurde kein Gerät gehört.
bluetooth-error-scan-time = { $time } ist keine Suchdauer; sie beträgt höchstens { $longest }

## show
bluetooth-show = Ein Gerät mit Akku und Signal anzeigen

## connect
bluetooth-connect = Ein Gerät verbinden und ein neues zuerst koppeln
bluetooth-connect-help = Der Desktop fragt nach dem Code, wenn das Koppeln einen braucht. Ein nie gekoppeltes Gerät muss bereit zum Koppeln sein und kurz zuvor von scan gehört worden sein.
bluetooth-consent-connect = { $device } verbinden? Es ist gekoppelt, aber nicht vertrauenswürdig.
bluetooth-consent-pair = Mit { $device } koppeln? Danach verbindet es sich ohne Nachfrage, und eine Tastatur oder Maus steuert diesen Computer.

## disconnect
bluetooth-disconnect = Ein Gerät trennen; es bleibt gekoppelt

## forget
bluetooth-forget = Ein Gerät und seine Kopplung entfernen
bluetooth-forget-help = Um das Gerät wieder zu verwenden, muss es neu gekoppelt werden.
bluetooth-forget-confirm = { $device } und seine Kopplung vergessen?
bluetooth-forgot = { $device } vergessen

## trust
bluetooth-trust = Ausgeben oder festlegen, ob sich ein Gerät ohne Nachfrage verbindet
bluetooth-trust-help = Ohne STATE wird es ausgegeben.
bluetooth-trust-state = Vertrauen oder nicht, oder zwischen beidem wechseln

## rename
bluetooth-rename = Einem Gerät einen eigenen Namen geben
bluetooth-rename-name = Wie es heißen soll
