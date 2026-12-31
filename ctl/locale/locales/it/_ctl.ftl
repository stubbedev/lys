### lysctl e lys-mcp: ciò che dice ogni comando

ctl-summary = Controlla il desktop lys

## Help
ctl-title-usage = Uso:
ctl-title-arguments = Argomenti
ctl-title-options = Opzioni
ctl-title-commands = Comandi
ctl-title-examples = Esempi
ctl-title-more = Altro
ctl-title-exit-status = Stato di uscita
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Multimedia e acquisizione
ctl-area-system = Sistema
ctl-area-apps = App
ctl-option-json = Stampa il risultato come JSON, e un’osservazione come una riga per valore
ctl-option-help = Mostra come usare il comando
ctl-option-version = Stampa la versione
ctl-option-yes = Fallo senza chiedere
ctl-command-help = Mostra come usare un comando
ctl-command-completion = Stampa i completamenti di una shell
ctl-command-man = Stampa la pagina di manuale
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } se omesso)
ctl-param-secret = { $help } ({ $stdin } lo chiede, o legge lo standard input)
ctl-param-stdin = { $help } ({ $stdin } legge lo standard input)
ctl-exit-done = fatto
ctl-exit-failed = non riuscito
ctl-exit-misused = la riga di comando è errata
ctl-exit-not-running = il servizio non è in esecuzione
ctl-exit-refused = rifiutato o annullato
ctl-exit-other-version = il servizio parla un’altra versione del suo protocollo
ctl-run-help = Esegui «{ $command }» per sapere come usarlo.
ctl-version = { $program } versione { $version }
ctl-man-section = Comandi utente
ctl-man-name = Nome
ctl-man-synopsis = Sinossi
ctl-effect-read = Non cambia nulla.
ctl-effect-write = Cambia ciò che si può ripristinare.
ctl-effect-destructive = Ciò che fa non si può annullare.
ctl-effect-undoes = Il comando che mostra lo annulla.
ctl-effect-undoes-sometimes = Ciò che fa non si può annullare, a meno che non mostri il comando che lo annulla.
ctl-effect-confirms = Può chiedere prima; { $flag } risponde di sì.
ctl-content-help = Viene stampato byte per byte. In JSON è testo, o dati base64 quando non è testo UTF-8.

## Questions
ctl-confirm-choices = [s/N]
ctl-confirm-yes-short = s
ctl-confirm-yes = sì
ctl-enter-secret = { $what }:
ctl-secret-value = il valore

## Results
ctl-yes = sì
ctl-no = no

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } non è in esecuzione
ctl-error-not-running-provided = { $service } non è in esecuzione (lo fornisce { $provider })
ctl-error-timeout = { $service } non ha risposto in tempo
ctl-error-missing = manca { $name }
ctl-error-no-parameter = non esiste il parametro { $name }
ctl-error-not-one-of = { $value } non è tra { $values }
ctl-error-not-duration = { $value } non è una durata come 30s o 5m
ctl-error-not-utf8 = non è testo UTF-8
ctl-error-not-boolean = { $value } non è né true né false
ctl-error-not-number = { $value } non è un numero
ctl-error-not-natural = { $value } non è un numero intero da 0 a { $largest }
ctl-error-not-integer = { $value } non è un numero intero
ctl-error-not-array = { $name }: { $value } non è un array
ctl-error-not-json-type = { $name }: { $value } non è un valore JSON di tipo { $type }
ctl-error-not-level = { $value } non è né un livello da 0 a 100 né un passo come +5 o -10
ctl-error-empty = è vuoto
ctl-error-no-path = "" non è un percorso
ctl-error-find-file = trovare il file { $value }
ctl-error-unknown-account = account sconosciuto: { $name }
ctl-error-unknown-folder = cartella sconosciuta: { $name }
ctl-error-unknown-app = app sconosciuta: { $name }
ctl-error-unknown-path = percorso sconosciuto: { $name }
ctl-error-unknown-launcher-row = riga del launcher sconosciuta: { $name }
ctl-error-write-json = scrivere il risultato come JSON
ctl-error-write-result = scrivere il risultato
ctl-error-nobody-to-ask = { $question } Non c’è nessuno a cui chiedere; { $flag } risponde di sì
ctl-error-read-answer = leggere la risposta
ctl-error-cancelled = annullato
ctl-error-secret-on-command-line = { $name }: un segreto non va sulla riga di comando; indica { $stdin } per fartelo chiedere, o per leggerlo dallo standard input
ctl-error-stdin-taken = { $name }: lo standard input è già stato letto per un altro valore
ctl-error-read-stdin = { $name }: leggere lo standard input
ctl-error-too-many = { $value } è un argomento di troppo
ctl-error-no-command = non esiste il comando { $command }
ctl-error-no-command-near = non esiste il comando { $command }; forse intendevi { $near }?
ctl-error-flag-value = argomento { $value } non valido per l’opzione «{ $flag }»
ctl-error-no-flag = opzione sconosciuta: { $flag }
ctl-error-flag-needs-value = l’opzione richiede un argomento: { $flag }
ctl-error-flag-syntax = sintassi dell’opzione errata: { $flag }
ctl-error-shell = SHELL è una tra { $shells }
ctl-error-write-completions = scrivere i completamenti di { $shell }
ctl-error-write-manual = scrivere la pagina di manuale
ctl-error-read-terminal = leggere le impostazioni del terminale
ctl-error-hide-typing = impedire al terminale di mostrare ciò che si digita
ctl-error-show-typing = far mostrare di nuovo al terminale ciò che si digita
ctl-error-not-connected = questo programma non è connesso al bus
ctl-error-close-bus = chiudere la connessione al bus

## Services
ctl-service-compositor = il compositor
ctl-service-shell = la shell

## What several nouns share
ctl-on = attivo
ctl-off = disattivo
ctl-workspace-help = Uno spazio di lavoro è il suo numero, il nome che gli dà una regola degli spazi di lavoro, e+1 o e-1 per il successivo o il precedente aperto di tutte le uscite, m+1 o m-1 per quello dell’uscita attiva, vuoto per il numero libero più basso, o previous per quello mostrato prima.
ctl-toward-output = il suo nome, una direzione a partire da quella attiva, o next
ctl-error-no-focused-output = nessuna uscita ha il focus
ctl-error-no-output-called = nessuna uscita si chiama { $name }
ctl-error-any-window = questo può finire su qualsiasi finestra, ed è aperta una che non va raggiunta
ctl-error-no-app-called = nessuna app si chiama { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } app si chiamano { $name }; indicane una con il suo id
    }
ctl-to-undo = per annullare:
ctl-undo = Annullare una modifica
ctl-undo-help = Una modifica si può annullare una volta, finché { $program } è in esecuzione.
ctl-undo-change = Ciò che la modifica ha mostrato
ctl-edit-clear = Una parte da svuotare; può essere ripetuta
ctl-error-edit-nothing = non c’è nulla da cambiare: indicare che cosa deve cambiare o che cosa svuotare
ctl-error-edit-both = { $part } è sia indicato sia da svuotare
ctl-error-edit-empty = { $part } è indicato senza nulla: svuotarlo con { $flag }
ctl-param-account = Il nome, l’indirizzo o l’id di un account
ctl-error-no-account-called = nessun account si chiama { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } account si chiamano { $name }; indicane uno con il suo id
    }
ctl-error-connection-gone = la connessione { $uuid } non esiste più

## Labels that many results have
ctl-label-name = Nome
ctl-label-state = Stato
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Uscita
ctl-label-app = App
ctl-label-device = Dispositivo
ctl-label-size = Dimensione
ctl-label-icon = Icona
ctl-label-kind = Tipo
ctl-label-address = Indirizzo
ctl-label-workspace = Spazio di lavoro
ctl-label-volume = Volume
ctl-label-muted = Muto
ctl-label-used = Usato
ctl-label-title = Titolo
ctl-label-profile = Profilo
ctl-label-folder = Cartella
ctl-label-file = File
ctl-label-path = Percorso
ctl-label-description = Descrizione
ctl-label-account = Account
ctl-label-layout = Layout
ctl-label-type = Tipo
ctl-label-status = Stato
ctl-label-total = Totale
ctl-label-available = Disponibile
ctl-label-modified = Modificato
ctl-label-date = Data
ctl-label-automatic = Automatico
ctl-label-port = Porta
ctl-label-error = Errore
