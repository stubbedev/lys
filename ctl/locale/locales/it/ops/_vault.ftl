### lysctl vault

vault-summary = La cassaforte Bitwarden
vault-service = la cassaforte
vault-now = ora
vault-the-vault = La cassaforte
vault-locked = bloccata
vault-label-items = Elementi
vault-label-synced = Sincronizzata
vault-label-syncing = Sincronizzazione
vault-label-error = Errore
vault-label-username = Nome utente
vault-label-fields = Campi
vault-error-no-field = { $name } non ha campi da mostrare
vault-error-no-item = nessun elemento si chiama { $name }
vault-error-several-items =
    { $count ->
       *[other] { $count } elementi si chiamano { $name }; indicane uno con il suo ID
    }
vault-error-reprompt = indica la password principale

## status
vault-status = Mostra se la cassaforte è aperta, e per quale account

## list
vault-list = Elenca gli elementi della cassaforte, senza il loro contenuto
vault-list-query = Solo quelli con queste parole nel nome, nel nome utente, nella cartella o negli indirizzi
vault-list-empty = Nessun elemento trovato.

## get
vault-get = Mostra un campo di un elemento
vault-get-help = Senza FIELD è il primo campo dell’elemento, che per un accesso è la password.
vault-get-item = Il nome o l’ID di un elemento, come li mostra list
vault-get-field = Cosa mostrarne
vault-get-password = La password principale, per un elemento che la chiede
vault-get-example-1 = mostra il codice di questo momento
vault-get-example-2 = chiede la password principale, che serve a un elemento protetto

## lock
vault-lock = Blocca la cassaforte

## sync
vault-sync = Scarica di nuovo la cassaforte aperta dal suo server
