### lysctl account

account-summary = Gli account di posta, calendari e contatti
account-service = il servizio degli account
account-label-provider = Fornitore
account-label-services = Usato per
account-label-imap = Server in entrata
account-label-smtp = Server in uscita
account-label-caldav = Calendari
account-label-carddav = Contatti
account-label-synced = Ultima sincronizzazione
account-label-client = Id client
account-label-guide = Guida
account-param-service = Il servizio
account-param-password = La password dell’account
account-empty = Nessun account è configurato.

## list
account-list = Elenca gli account e lo stato dei loro servizi

## show
account-show = Mostra un account con i suoi server

## add
account-add = Aggiungi un account dal suo indirizzo
account-add-help = I suoi server vengono cercati, e vanno indicati solo quelli non trovati. Un account Google o Microsoft 365 non richiede password: accedi in seguito con sign-in.
account-add-example = configura posta e calendari e chiede la password
account-add-address = L’indirizzo di posta
account-add-name = Come chiamare l’account, il suo indirizzo se non indicato
account-add-person = Il tuo nome, come lo vedono i destinatari
account-add-service = Per cosa si usa l’account, quante volte serve; posta se non indicato
account-add-mail-server = Il server { $protocol }, come HOST o HOST:PORTA; la porta di STARTTLS lo sceglie
account-add-dav-server = L’indirizzo https del server { $protocol }
account-add-username = Il nome utente sui server, l’indirizzo se non indicato
account-added = aggiunto
account-added-sign-in = aggiunto; sign-in effettua l’accesso
account-error-no-server = nessun server { $protocol } trovato per { $address }; indicalo con { $flag }
account-error-no-password = questo account richiede la password: { $flag }
account-error-bad-server = { $value } non è né HOST né HOST:PORTA
account-error-bad-name = { $name } non ha lettere dalla a alla z né cifre
account-error-taken = esiste già un account con id { $name }

## remove
account-remove = Dimentica un account con le sue password e il suo accesso
account-remove-confirm = Dimenticare l’account { $name } con le sue password?
account-removed = dimenticato

## use
account-use = Attiva o disattiva un servizio di un account
account-use-help = Un server mancante viene cercato. Se l’accesso non consente ancora il servizio, il prossimo sign-in lo chiede.
account-use-state = Se l’account si usa per questo

## password
account-password = Cambia la password di un account
account-password-service = Solo per questo servizio, che avrà una sua password
account-password-kept = password salvata

## sign-in
account-sign-in = Inizia l’accesso a un account in un browser
account-sign-in-help = Mostra l’indirizzo della pagina su cui accedere. I servizi dell’account si connettono una volta fatto lì; list ne mostra lo stato.

## sync
account-sync = Sincronizza un account adesso
account-sync-help = Ritorna appena i servizi dell’account hanno iniziato a cercare, non quando hanno finito; list ne mostra lo stato.
account-syncing = cerca le modifiche

## clients
account-clients = Elenca i client OAuth con cui accedono gli account
account-clients-empty = A nessun fornitore si accede così.

## set-client
account-set-client = Imposta il client OAuth di un fornitore
account-set-client-help = lys non ha un client proprio. clients mostra la guida per ottenerne uno.
account-set-client-provider = Il fornitore, come lo mostra clients
account-set-client-id = L’id client
account-set-client-secret = Il segreto del client, se il fornitore ne dà uno

## watch
account-watch = Mostra gli account e il loro stato, ora e quando cambiano
