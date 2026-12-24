### lysctl network

network-summary = Come è connesso il computer, e le connessioni salvate
network-param-connection = Il nome o l’UUID di una connessione, come li mostra list
network-after-sign-in = dopo un accesso
network-label-internet = Internet
network-label-over = Tramite
network-label-wired = Cablata
network-label-wifi = Wi-Fi
network-label-gateway = Gateway
network-label-dns = DNS
network-error-no-connection = nessuna connessione si chiama { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } connessioni si chiamano { $name }; indicane una con il suo UUID
    }
network-error-no-radio = questo computer non ha radio da spegnere

## status
network-status = Mostra a cosa è connesso il computer

## airplane
network-airplane = Stampa se la modalità aereo è attiva, oppure attivala o disattivala
network-airplane-help = La modalità aereo spegne ogni radio, tra cui Wi-Fi e Bluetooth. Senza STATE viene stampata.
network-airplane-state = Attivala o disattivala, o passa dall’una all’altra

## list
network-list = Elenca le connessioni salvate e segna quelle attive
network-list-empty = Nessuna connessione è salvata.

## show
network-show = Mostra una connessione salvata

## connect
network-connect = Attiva una connessione salvata
network-connect-help = Il desktop chiede una password non salvata. A una nuova rete Wi-Fi ti colleghi con wifi connect.

## disconnect
network-disconnect = Disattiva una connessione, che resta salvata

## autoconnect
network-autoconnect = Stampa o imposta se una connessione si attiva da sola
network-autoconnect-help = Senza STATE viene stampato.
network-autoconnect-state = Lasciala attivare da sola o no, o passa dall’uno all’altro

## proxy
network-proxy = Stampa o imposta come una connessione trova il suo proxy
network-proxy-help = PROXY è { $none }, { $auto }, che chiede alla rete, o l’indirizzo di un file PAC. Senza di esso viene stampato il proxy. Una modifica vale dalla prossima attivazione della connessione.
network-proxy-proxy = Cosa usare d’ora in poi
network-proxy-none = Connettiti direttamente
network-proxy-auto = Chiedi alla rete

## forget
network-forget = Elimina una connessione salvata e la sua password
network-forget-confirm = Dimenticare la connessione { $name } e la sua password?
network-forgot = { $name } dimenticata

## watch
network-watch = Stampa lo stato ora e ogni volta che cambia
