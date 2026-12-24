### lysctl secret

secret-summary = Le password e le chiavi del portachiavi
secret-service = il portachiavi
secret-locked = bloccato
secret-unlocked = sbloccato
secret-kept = salvato
secret-deleted = eliminato
secret-label-label = Etichetta
secret-label-attributes = Attributi
secret-label-secrets = Segreti
secret-param-item = L’etichetta o il percorso di un segreto, come li mostra list
secret-error-no-collection = nessuna raccolta si chiama { $name }
secret-error-no-secret = nessun segreto si chiama { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } segreti si chiamano { $name }; indicane uno con il suo percorso
    }
secret-error-not-text = il segreto non è testo, e JSON può contenere solo testo
secret-error-not-attribute = { $name } non è nella forma NAME=VALUE
secret-error-not-path = { $name } non è un percorso del portachiavi
secret-error-empty-label = l’etichetta è vuota

## list
secret-list = Elenca i segreti, senza il loro contenuto
secret-list-help = Dei segreti di una raccolta bloccata si vede solo il percorso.
secret-list-query = Solo quelli la cui etichetta, percorso o attributi contengono questo
secret-list-collection = Solo quelli di una raccolta, indicata con la sua etichetta o il suo percorso
secret-list-empty = Nessun segreto trovato nelle raccolte sbloccate.

## get
secret-get = Stampa il contenuto di un segreto
secret-get-help = Un portachiavi bloccato viene prima sbloccato, e ne viene chiesta la password.

## set
secret-set = Salva un segreto nel portachiavi
secret-set-help = Un segreto con gli stessi attributi viene sostituito. Senza attributi, è l’etichetta a distinguere i segreti.
secret-set-label = Come chiamare il segreto
secret-set-value = Ciò che contiene
secret-set-attribute = Un NAME=VALUE con cui ritrovarlo, quante volte serve
secret-set-example-1 = chiedi la password e salvala
secret-set-example-2 = salvalo dove i programmi cercano quell’attributo

## remove
secret-remove = Elimina un segreto dal portachiavi
secret-remove-confirm = Eliminare definitivamente il segreto { $name }?

## collections
secret-collections = Elenca le raccolte che contengono i segreti
secret-collections-empty = Non ci sono raccolte.
