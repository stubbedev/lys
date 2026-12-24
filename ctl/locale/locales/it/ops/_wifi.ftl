### lysctl wifi

wifi-summary = Le reti senza fili intorno al computer e quelle salvate
wifi-connected = connessa
wifi-saved = salvata
wifi-new = nuova
wifi-label-network = Rete
wifi-label-signal = Segnale
wifi-label-security = Sicurezza
wifi-label-wifi = Wi-Fi
wifi-error-no-wifi = questo computer non ha il Wi-Fi
wifi-error-off = il Wi-Fi è spento; wifi power lo accende
wifi-error-not-in-range = la rete non è nel raggio: { $name }
wifi-error-passphrase-needed = una rete protetta richiede una password: { $name }; indica la passphrase
wifi-error-open = una rete aperta non accetta password: { $name }
wifi-error-enterprise-sign-in = una rete aziendale non salvata accede con impostazioni EAP: { $name }; collegati dal menu di rete
wifi-error-enterprise-password = una rete aziendale accede con impostazioni EAP, non con una sola password: { $name }; collegati dal menu di rete
wifi-error-security-not-hidden = solo una rete nascosta non dice come è protetta; indica che è nascosta, o tralascia la sicurezza
wifi-error-no-saved-network = nessuna rete salvata si chiama { $name }

## status
wifi-status = Mostra se il Wi-Fi è acceso e a quale rete è connesso

## watch
wifi-watch = Stampa lo stato ora e quando il Wi-Fi cambia rete
wifi-watch-help = Un segnale che diventa solo più forte o più debole non stampa nulla.

## power
wifi-power = Stampa se il Wi-Fi è acceso, oppure accendilo o spegnilo
wifi-power-help = Senza STATE viene stampato lo stato.
wifi-power-state = Accendilo o spegnilo, o passa dall’uno all’altro

## list
wifi-list = Elenca le reti nel raggio e quelle salvate
wifi-list-help = Le reti nel raggio sono quelle rilevate di recente; scan ascolta di nuovo.
wifi-list-empty = Non ci sono reti.

## scan
wifi-scan = Cerca le reti ed elenca quelle nel raggio
wifi-scan-empty = Nessuna rete è nel raggio.

## connect
wifi-connect = Connettiti a una rete
wifi-connect-help = Una rete salvata non richiede passphrase; quella indicata sostituisce quella salvata. A una rete che accede con un account ti colleghi prima dal menu di rete, e poi per nome.
wifi-connect-example-1 = collegati a una rete chiedendo la sua passphrase
wifi-connect-example-2 = collegati a una rete nascosta con la passphrase presa da un file
wifi-connect-network = Il nome della rete
wifi-connect-passphrase = La passphrase della rete
wifi-connect-hidden = Cerca una rete che nasconde il suo nome
wifi-connect-security = Come è protetta una rete nascosta, { $default } se ha una passphrase

## disconnect
wifi-disconnect = Lascia la rete, che resta salvata
wifi-disconnected = disconnesso

## forget
wifi-forget = Elimina una rete salvata e la sua passphrase
wifi-forget-network = Il nome di una rete salvata
wifi-forget-confirm = Dimenticare la rete { $name } e la sua passphrase?
wifi-forgot = { $name } dimenticata
