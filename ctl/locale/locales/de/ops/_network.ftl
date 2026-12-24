### lysctl network

network-summary = Wie der Computer verbunden ist, und die gespeicherten Verbindungen
network-param-connection = Der Name oder die UUID einer Verbindung, wie list sie zeigt
network-after-sign-in = nach einer Anmeldung
network-label-internet = Internet
network-label-over = Über
network-label-wired = Kabel
network-label-wifi = WLAN
network-label-gateway = Gateway
network-label-dns = DNS
network-error-no-connection = keine Verbindung heißt { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } Verbindungen heißen { $name }; nennen Sie eine davon über ihre UUID
    }
network-error-no-radio = dieser Computer hat kein Funkmodul zum Ausschalten

## status
network-status = Zeigen, womit der Computer verbunden ist

## airplane
network-airplane = Ausgeben, ob der Flugmodus an ist, oder ihn ein- oder ausschalten
network-airplane-help = Der Flugmodus schaltet jedes Funkmodul aus, darunter WLAN und Bluetooth. Ohne STATE wird er ausgegeben.
network-airplane-state = Ein- oder ausschalten oder zwischen beidem wechseln

## list
network-list = Die gespeicherten Verbindungen auflisten und die aktiven markieren
network-list-empty = Keine Verbindung ist gespeichert.

## show
network-show = Eine gespeicherte Verbindung zeigen

## connect
network-connect = Eine gespeicherte Verbindung aufbauen
network-connect-help = Der Desktop fragt nach einem Passwort, das nicht gespeichert ist. Einem neuen WLAN treten Sie mit wifi connect bei.

## disconnect
network-disconnect = Eine Verbindung trennen, sie bleibt gespeichert

## autoconnect
network-autoconnect = Ausgeben oder festlegen, ob eine Verbindung von selbst aufgebaut wird
network-autoconnect-help = Ohne STATE wird es ausgegeben.
network-autoconnect-state = Sie von selbst aufbauen lassen oder nicht oder zwischen beidem wechseln

## proxy
network-proxy = Ausgeben oder festlegen, wie eine Verbindung ihren Proxy findet
network-proxy-help = PROXY ist { $none }, { $auto }, was das Netzwerk fragt, oder die Adresse einer PAC-Datei. Ohne ihn wird der Proxy ausgegeben. Eine Änderung gilt ab dem nächsten Aufbau der Verbindung.
network-proxy-proxy = Was ab jetzt verwendet wird
network-proxy-none = Direkt verbinden
network-proxy-auto = Das Netzwerk fragen

## forget
network-forget = Eine gespeicherte Verbindung und ihr Passwort löschen
network-forget-confirm = Die Verbindung { $name } und ihr Passwort vergessen?
network-forgot = { $name } vergessen

## watch
network-watch = Den Status jetzt ausgeben und wann immer er sich ändert
