### lysctl vpn

vpn-summary = Le VPN salvate, e la loro attivazione e disattivazione
vpn-service = il servizio VPN
vpn-param-vpn = Il nome o l’UUID di una VPN, come li mostra list
vpn-label-vpn = VPN
vpn-error-no-vpn = nessuna VPN si chiama { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPN si chiamano { $name }; indicane una con il suo UUID
    }

## status
vpn-status = Mostra se una VPN è attiva, e quale

## list
vpn-list = Elenca le VPN salvate e segna quelle attive
vpn-list-empty = Nessuna VPN è salvata.

## show
vpn-show = Mostra una VPN salvata

## connect
vpn-connect = Attiva una VPN salvata
vpn-connect-help = Il desktop chiede una password non salvata. Si attende un accesso nel browser.

## disconnect
vpn-disconnect = Disattiva una VPN, che resta salvata

## complete-sign-in
vpn-complete-sign-in = Passa la risposta del browser all’accesso VPN che la attende
vpn-complete-sign-in-help = Il desktop esegue questo comando quando un browser viene mandato a un indirizzo globalprotectcallback: alla fine di un accesso.
vpn-complete-sign-in-uri = L’indirizzo a cui è stato mandato il browser

## watch
vpn-watch = Stampa lo stato ora e ogni volta che cambia
