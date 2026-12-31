### lysctl todo

todo-summary = Le attività e i loro elenchi
todo-param-todo = Il nome o l’uid di un’attività
todo-label-todo = Attività
todo-label-due = Scadenza
todo-label-list = Elenco
todo-label-done = Fatta
todo-empty = Non c’è niente da fare.
todo-error-none-called = nessuna attività si chiama { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } attività si chiamano { $name }; indicane una con il suo uid
    }

## list
todo-list = Elenca le attività da fare
todo-list-list = Il nome dell’unico elenco da mostrare
todo-list-done = Elenca invece le ultime attività fatte

## search
todo-search = Trova attività dalle loro parole
todo-search-words = Le parole da cercare
todo-search-empty = Nessuna attività contiene queste parole.

## add
todo-create = Aggiungi un’attività a parole
todo-create-help = Vengono capiti un giorno, un’ora, la ripetizione e !, !! o !!! per l’urgenza.
todo-create-example = aggiungi un’attività che scade lunedì
todo-create-words = Che cosa fare, ed entro quando
todo-create-list = L’elenco a cui aggiungerla, quello abituale se non indicato

## edit
todo-edit = Modifica un’attività da fare
todo-edit-help = Cambia solo ciò che è indicato. Le parole sono lette come quelle di una nuova attività: un giorno, un’ora, la ripetizione e l’urgenza cambiano questi, e il resto è il suo nuovo nome. In un altro giorno mantiene la sua ora.
todo-edit-example-1 = far scadere un’attività martedì, e renderla più urgente
todo-edit-example-2 = lasciare un’attività senza scadenza, in un altro elenco
todo-edit-words = Che cosa deve cambiare: un nuovo nome, un giorno, un’ora
todo-edit-list = L’elenco in cui spostarla, con le sue parti e tutte le sue volte
todo-edit-times = Quali volte di un’attività che si ripete: questa, questa e le successive, o tutte

## done
todo-done = Segna un’attività come fatta

## reopen
todo-reopen = Riporta tra quelle da fare un’attività fatta

## delete
todo-delete = Elimina un’attività con le sue parti
todo-delete-confirm = Eliminare { $name }?
todo-delete-help = Un’attività che ti è stata assegnata in un documento o in una chat si elimina solo se si può eliminare anche il suo originale.
todo-delete-originals = Elimina anche gli originali delle attività che ti sono state assegnate in un documento o in una chat, che non si possono recuperare
todo-delete-originals-confirm = Eliminare { $name } e gli originali, nei documenti e nelle chat, di ciò che ti è stato assegnato? Quelli non si possono recuperare.

## watch
todo-watch = Stampa le attività da fare, ora e quando cambiano
