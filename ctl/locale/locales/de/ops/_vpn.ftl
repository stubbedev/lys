### lysctl vpn

vpn-summary = Die gespeicherten VPNs und ihr Auf- und Abbau
vpn-service = der VPN-Dienst
vpn-param-vpn = Der Name oder die UUID eines VPN, wie list sie zeigt
vpn-label-vpn = VPN
vpn-error-no-vpn = kein VPN heißt { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPNs heißen { $name }; nennen Sie eines davon über seine UUID
    }

## status
vpn-status = Zeigen, ob ein VPN aktiv ist, und welches

## list
vpn-list = Die gespeicherten VPNs auflisten und die aktiven markieren
vpn-list-empty = Kein VPN ist gespeichert.

## show
vpn-show = Ein gespeichertes VPN zeigen

## connect
vpn-connect = Ein gespeichertes VPN aufbauen
vpn-connect-help = Der Desktop fragt nach einem Passwort, das nicht gespeichert ist. Auf eine Anmeldung im Browser wird gewartet.

## disconnect
vpn-disconnect = Ein VPN trennen, es bleibt gespeichert

## complete-sign-in
vpn-complete-sign-in = Die Antwort des Browsers an die VPN-Anmeldung übergeben, die darauf wartet
vpn-complete-sign-in-help = Der Desktop führt dies aus, wenn ein Browser am Ende einer Anmeldung an eine globalprotectcallback:-Adresse geschickt wird.
vpn-complete-sign-in-uri = Die Adresse, an die der Browser geschickt wurde

## watch
vpn-watch = Den Status jetzt ausgeben und wann immer er sich ändert
