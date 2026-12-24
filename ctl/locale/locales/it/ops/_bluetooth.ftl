### lysctl bluetooth

bluetooth-summary = L’adattatore Bluetooth e i dispositivi vicini
bluetooth-connected = connesso
bluetooth-paired = associato
bluetooth-new = nuovo
bluetooth-scanning = in ricerca
bluetooth-label-battery = Batteria
bluetooth-label-trusted = Attendibile
bluetooth-label-signal = Segnale
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Connessi
bluetooth-label-discoverable = Visibile
bluetooth-label-scanning = In ricerca
bluetooth-param-device = Il nome o l’indirizzo di un dispositivo, come li mostra list
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, che non dà il proprio nome ({ $details })
bluetooth-identity-renamed = { $name }, che si fa chiamare { $itself } ({ $details })
bluetooth-error-no-device = nessun dispositivo si chiama { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } dispositivi si chiamano { $name }; indicane uno con il suo indirizzo
    }
bluetooth-error-no-adapter = questo computer non ha un adattatore Bluetooth
bluetooth-error-off = è spento; bluetooth power lo accende
bluetooth-error-gone = il dispositivo { $address } non c’è più

## status
bluetooth-status = Mostra l’adattatore e ciò che è connesso

## watch
bluetooth-watch = Stampa lo stato ora e a ogni cambiamento

## power
bluetooth-power = Stampa se il Bluetooth è acceso, oppure accendilo o spegnilo
bluetooth-power-help = Senza STATE viene stampato lo stato.
bluetooth-power-state = Accendilo o spegnilo, oppure alterna tra i due

## discoverable
bluetooth-discoverable = Stampa o imposta se altri dispositivi possono trovare questo computer
bluetooth-discoverable-help = Senza STATE viene stampato. L’adattatore lo disattiva da solo dopo un po’.
bluetooth-discoverable-state = Lasciarlo trovare o no, oppure alterna tra i due

## name
bluetooth-name = Stampa o imposta il nome che vedono gli altri dispositivi
bluetooth-name-help = Senza NAME viene stampato il nome.
bluetooth-name-name = Come chiamare questo computer

## list
bluetooth-list = Elenca i dispositivi e segna quelli connessi
bluetooth-list-help = I dispositivi sono quelli associati e quelli rilevati di recente; scan ne cerca altri.
bluetooth-list-empty = Non ci sono dispositivi.

## scan
bluetooth-scan = Cerca dispositivi ed elencali
bluetooth-scan-help = Un dispositivo si annuncia solo mentre è acceso e pronto per l’associazione.
bluetooth-scan-for = Per quanto cercare, al massimo { $longest }
bluetooth-scan-empty = Nessun dispositivo rilevato.
bluetooth-error-scan-time = { $time } non è una durata di ricerca valida, che è al massimo { $longest }

## show
bluetooth-show = Mostra un dispositivo, la sua batteria e il suo segnale

## connect
bluetooth-connect = Connetti un dispositivo, associandolo prima se è nuovo
bluetooth-connect-help = Il desktop chiede il codice quando l’associazione ne richiede uno. Un dispositivo mai associato deve essere pronto per l’associazione e rilevato da scan poco prima.
bluetooth-consent-connect = Connettere { $device }? È associato, ma non attendibile.
bluetooth-consent-pair = Associare { $device }? Da allora si connette senza chiedere, e una tastiera o un mouse controlla questo computer.

## disconnect
bluetooth-disconnect = Disconnetti un dispositivo, che resta associato

## forget
bluetooth-forget = Rimuovi un dispositivo e la sua associazione
bluetooth-forget-help = Per usare di nuovo il dispositivo bisogna associarlo di nuovo.
bluetooth-forget-confirm = Dimenticare { $device } e la sua associazione?
bluetooth-forgot = { $device } dimenticato

## trust
bluetooth-trust = Stampa o imposta se un dispositivo si connette senza chiedere
bluetooth-trust-help = Senza STATE viene stampato.
bluetooth-trust-state = Consideralo attendibile o no, oppure alterna tra i due

## rename
bluetooth-rename = Dai a un dispositivo un nome tuo
bluetooth-rename-name = Come chiamarlo
