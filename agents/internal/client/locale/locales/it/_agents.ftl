agents-title = Agenti
agents-sessions = Progetti e sessioni
agents-untitled = Nuova sessione
agents-works = Al lavoro
agents-waits = Attende te
agents-failed = Non riuscita
agents-finished = Fatto
agents-new = Nuova sessione
agents-new-in = Nuova sessione in { $project }
agents-open-project = Apri un progetto…
agents-choose-project = Scegli la cartella di un progetto
agents-search = Cerca sessioni
agents-first = Inizia la prima sessione
agents-more = Mostra altre
agents-nothing-found = Nessun risultato
agents-nothing-found-detail = Nessuna sessione ha queste parole nel titolo.
agents-no-project-open = Apri un progetto
agents-no-project-open-detail = Un progetto è una cartella in cui lavorano gli agenti. Le sue sessioni sono elencate qui.
agents-none-open = Nessuna sessione aperta
agents-none-open-detail = Scegline una o premi { $key } per iniziarne una.
agents-lost = Il servizio degli agenti non risponde. Si riprova.
agents-read-failed = Impossibile leggere le sessioni
agents-find-failed = Questa sessione non esiste
agents-begin-failed = Impossibile iniziare la sessione
agents-no-project = Questa non è una cartella
agents-open-failed = Impossibile aprire il progetto
agents-try-again = Riprova
agents-undo = Annulla
agents-cancel = Annulla
agents-close = Chiudi
agents-open = Apri
agents-shortcuts = Scorciatoie da tastiera
agents-keys-sessions = Sessioni
agents-keys-window = Finestra
agents-next-session = Sessione successiva
agents-previous-session = Sessione precedente
agents-sidebar-toggle = Mostra o nascondi la barra laterale
agents-sidebar-show = Mostra barra laterale
agents-sidebar-hide = Nascondi barra laterale
agents-sidebar-close = Chiudi la barra laterale
agents-sidebar-width = Larghezza della barra laterale
agents-next-pane = Riquadro successivo
agents-copy-code = Copia codice
agents-copy-failed = Impossibile copiare
agents-earlier = Mostra i precedenti
agents-earlier-failed = Impossibile leggere i messaggi precedenti
agents-thinking = Sta pensando…
agents-thought = Ha pensato
agents-thought-for = Ha pensato per { $time }
agents-retrying = Il modello non ha risposto ({ $why }). Nuovo tentativo.
agents-folding = Riassume l’inizio della sessione per fare spazio
agents-stopped = Interrotto
agents-stopped-length = La risposta si interrompe qui: ha raggiunto la lunghezza massima.
agents-stopped-declined = Il modello ha rifiutato di continuare.
agents-stopped-interrupted = Interrotto qui perché il servizio è terminato.
agents-peer-said = Dalla sessione “{ $session }”
agents-picture = Immagine
agents-file = File { $name }
agents-call-runs = in corso
agents-call-never = non eseguito
agents-call-denied = negato
agents-call-cancelled = interrotto
agents-call-unknown = esito sconosciuto
agents-call-exit = stato di uscita { $status }
agents-call-empty = Non c’è altro.
agents-ran-by-user = eseguito da te
agents-hook-refused = L’hook { $hook } lo ha rifiutato: { $text }
agents-hook-halted = L’hook { $hook } ha terminato il lavoro: { $text }
agents-hook-told = L’hook { $hook } dice: { $text }
agents-hook-failed = L’hook { $hook } non è riuscito: { $text }
agents-conversation = Conversazione
agents-rename = Rinomina
agents-renamed = Rinominata in “{ $session }”
agents-delete = Elimina
agents-deleted = “{ $session }” eliminata
agents-redo = Ripeti
agents-undo-failed = Non è stato possibile annullare
agents-change-failed = Non è stato possibile modificare
agents-keys-write = Scrittura
agents-field = Messaggio
agents-send = Invia
agents-new-line = Nuova riga
agents-stop = Ferma
agents-stop-failed = Non è stato possibile fermarlo
agents-send-failed = Non è stato inviato: { $why }
agents-no-model = Nessun modello è configurato. Aggiungi un fornitore di IA nelle impostazioni.
agents-model = Modello
agents-queued = Aspetta che il modello ci arrivi
agents-queued-still = Non è stato inviato prima che il servizio finisse
agents-queued-from = Da “{ $session }”: { $text }
agents-go-on = Continua
agents-take-back = Riprendi
agents-take-back-failed = Non è stato possibile riprenderlo
agents-add-files = Aggiungi file
agents-remove-file = Rimuovi { $name }
agents-too-many-files = Con un messaggio vanno al massimo { $count } file.
agents-file-unread = Non è stato possibile leggere un file.
agents-offered = Comandi e file
agents-offers-failed = Non è stato possibile leggere che cosa si può mettere qui.
agents-to-ask = Vai a ciò che viene chiesto
agents-more-asked = { $count ->
    [one] Dopo aspetta un’altra domanda
   *[other] Dopo aspettano altre { $count } domande
}
agents-asked-by = Lo chiede l’agente “{ $agent }”.
agents-asked-for = Lo ha voluto la sessione “{ $session }”, non tu.
agents-ask-run = Eseguire questo comando?
agents-ask-folder = Nella cartella { $folder }
agents-ask-change = Modificare { $path }?
agents-ask-do = Consentire questo?
agents-ask-questions = Alcune domande
agents-ask-password = Un programma chiede una password
agents-ask-password-about = Ciò che digiti non viene mostrato e va solo a questo programma. L’agente non lo vede mai.
agents-ask-password-guessed = È un’ipotesi. Se il programma non chiede una password, l’agente può scrivere qui da solo.
agents-no-password = Non è una password
agents-exact = Che cosa fa esattamente
agents-diff-none = Il testo resta com’è.
agents-diff-large = La modifica è troppo grande per essere mostrata qui: si aggiungono { $added } righe e se ne tolgono { $removed }.
agents-once = Consenti una volta
agents-always-project = Sempre per questo progetto
agents-always-agent = Sempre per questo agente
agents-always-peer = Sempre per questa sessione
agents-always-allows = “{ $button }” consente d’ora in poi, senza chiedere:
agents-deny = Nega
agents-answer-failed = La risposta non è arrivata
agents-answer = Rispondi
agents-no-answer = Salta
agents-yes = Sì
agents-no = No
agents-open-page = Apri { $host }
agents-allowed = Che cosa è sempre consentito…
agents-allowed-in = Sempre consentito in { $project }
agents-allowed-none = Ancora niente. Ciò che consenti sempre per questo progetto compare qui.
agents-allowed-failed = Non è stato possibile leggere che cosa è sempre consentito
agents-ask-again = Chiedi di nuovo
agents-effort = Impegno
agents-effort-default = Predefinito
agents-effort-default-detail = Quello che il modello fa da sé
agents-effort-none = Nessuno
agents-effort-none-detail = Risponde subito, per le cose più semplici
agents-effort-minimal = Minimo
agents-effort-minimal-detail = Veloce ed economico, per piccole modifiche
agents-effort-low = Basso
agents-effort-low-detail = Rapido, per compiti chiari
agents-effort-medium = Medio
agents-effort-medium-detail = Richiede un po’ di tempo, adatto a quasi tutto
agents-effort-high = Alto
agents-effort-high-detail = Più lento e costoso, per problemi difficili
agents-effort-xhigh = Molto alto
agents-effort-xhigh-detail = Molto più lento e costoso, per lavori lunghi
agents-effort-max = Massimo
agents-effort-max-detail = Il più lento e costoso, quando nient’altro basta
agents-trash = Eliminate di recente
agents-trash-detail = Le sessioni eliminate si possono recuperare per { $days } giorni. Poi spariscono per sempre.
agents-trash-when = { $project } · eliminata: { $time }
agents-bring-back = Recupera
agents-brought-back = “{ $session }” recuperata
agents-spent = Contesto e costo
agents-context-full = Contesto pieno al { $percent }%
agents-dollars = { $amount } $
agents-dollars-under = meno di { $amount } $
agents-tokens = { $count } token
agents-tokens-of = { $count } di { $most } token
agents-context = Contesto
agents-context-detail = Quello che il modello legge a ogni messaggio. Quando è quasi pieno, l’inizio della sessione viene riassunto.
agents-cost = Costo finora
agents-cost-detail = Con gli agenti avviati da questa sessione
agents-cost-unknown = Sconosciuto
agents-cost-unknown-detail = lys non conosce il prezzo di tutti i modelli di questa sessione. Puoi indicarlo nel fornitore, nelle impostazioni.
agents-cost-flat = Nessun costo per token
agents-cost-over = più di { $cost }
agents-read-new = Letto
agents-read-again = Riletto
agents-read-again-detail = Il modello lo conosceva ancora, e costa meno
agents-wrote = Scritto
agents-fold = Riassumi ora
agents-fold-failed = Non è stato possibile riassumere la sessione
agents-review = Esamina…
agents-review-project = Che cosa porta il progetto…
agents-review-failed = Non è stato possibile leggere che cosa porta il progetto
agents-brings = Questo progetto porta { $what }. Niente viene usato finché non ti fidi del progetto.
agents-brings-changed = Questo è cambiato da quando ti fidi del progetto: { $what }.
agents-brings-hooks = { $count } hook
agents-brings-servers = { $count } server MCP
agents-brings-commands = { $count ->
    [one] { $count } comando
   *[other] { $count } comandi
}
agents-brings-skills = { $count } skill
agents-brings-agents = { $count ->
    [one] { $count } tipo di agente
   *[other] { $count } tipi di agente
}
agents-brings-hook = Hook { $name }
agents-brings-server = Server MCP { $name }
agents-brings-command = Comando { $name }
agents-brings-skill = Skill { $name }
agents-brings-agent = Agente { $name }
agents-brings-nothing = Questo progetto non porta hook, server MCP o comandi.
agents-brings-problem = Non si può usare: { $why }
agents-brings-long = È troppo lungo per mostrarlo qui. Apri il file per leggerlo.
agents-trust-ask = Fidarsi di { $project }?
agents-trusted = Ti fidi di { $project }
agents-trust-means = Se ti fidi, i suoi hook e server MCP vengono eseguiti con i tuoi permessi, senza chiedere. Il resto è ciò che viene detto agli agenti. Se qualcosa cambia, ti viene chiesto di nuovo. Una sessione già iniziata non riceve nuovi server MCP.
agents-trust = Fidati di questo progetto
agents-trust-end = Non fidarti più
agents-trust-not = Non fidarti
agents-trusts = Ti fidi di { $project }
agents-trusts-not = Non ti fidi più di { $project }
agents-trust-stale = Il progetto è cambiato da quando lo hai esaminato
agents-go-back = Torna indietro…
agents-go-back-here = Torna a prima di questo…
agents-only-files = Solo file
agents-back-choose = Tornare a prima di quale messaggio?
agents-back-earlier = Per messaggi più vecchi, premi prima “Mostra i precedenti” sopra la conversazione.
agents-back-failed = La sessione non è potuta tornare indietro
agents-back-busy = La sessione o un’altra di questo progetto è al lavoro
agents-back-both = La conversazione e i file
agents-back-conversation = Solo la conversazione
agents-back-files = Solo i file
agents-back-ask = Tornare a prima di “{ $text }”?
agents-back-drops = Quello che è stato detto da lì in poi sparisce, e il tuo messaggio torna nel campo.
agents-back-undo = Puoi annullare.
agents-back-undone = Annulla il ritorno indietro
agents-back-do = Torna indietro
agents-went-back = Tornato a prima di “{ $text }”
agents-back-created = { $path } ritorna
agents-back-changed = { $path } torna com’era
agents-back-deleted = { $path } viene eliminato
agents-back-by-other = { $change }, non da questa sessione
agents-back-not-kept = I file non sono stati conservati in quel momento, quindi torna indietro solo la conversazione.
agents-back-same = I file del progetto sono com’erano allora.
agents-back-count = { $count ->
    [one] Cambia { $count } file del progetto:
   *[other] Cambiano { $count } file del progetto:
}
agents-back-others = { $count ->
    [one] { $count } di questi è stato scritto per ultimo da te o da un altro programma, non da questa sessione.
   *[other] { $count } di questi sono stati scritti per ultimi da te o da un altro programma, non da questa sessione.
}
agents-back-more = e altri { $count }
agents-back-stays = Questo non si può annullare: ciò che hanno fatto i comandi, i file fuori dal progetto e quelli che git ignora.
agents-back-left = { $count ->
    [one] { $count } file è stato scritto nel frattempo e resta com’è: { $files }
   *[other] { $count } file sono stati scritti nel frattempo e restano come sono: { $files }
}
agents-editor = Scrivi nel tuo editor
agents-editor-none = Imposta $VISUAL o $EDITOR per scrivere in un editor
agents-editor-failed = Impossibile prendere il testo dal tuo editor
agents-find = Cerca nella conversazione
agents-find-nth = { $nth } di { $count }
agents-find-before = Precedente
agents-find-after = Successivo
agents-more-actions = Altre azioni
agents-add = Aggiungi file, comandi e altro
agents-add-mention = Menziona un file del progetto
agents-add-command = Esegui un comando
agents-changes = Modifiche
agents-approvals = Quando chiede
agents-approvals-rules = Chiedi prima
agents-approvals-rules-detail = Chiede prima dei comandi e delle modifiche indicate dalle tue regole
agents-approvals-all = Non chiedere mai
agents-approvals-all-detail = Esegue e modifica tutto senza chiedere, tranne ciò che le tue regole vietano
agents-tokens-thousands = { $count } mila token
agents-did-run =
    { $count ->
        [one] un comando eseguito
       *[other] { $count } comandi eseguiti
    }
agents-did-read =
    { $count ->
        [one] un file letto
       *[other] { $count } file letti
    }
agents-did-search =
    { $count ->
        [one] una ricerca
       *[other] { $count } ricerche
    }
agents-did-edit =
    { $count ->
        [one] un file modificato
       *[other] { $count } file modificati
    }
agents-did-fetch =
    { $count ->
        [one] una pagina aperta
       *[other] { $count } pagine aperte
    }
agents-did-other =
    { $count ->
        [one] un passaggio
       *[other] { $count } passaggi
    }
agents-field-new = Chiedi una modifica a { $project }, o qualcosa in merito
agents-field-goes-on = Rispondi…
agents-new-ask = Che cosa facciamo in { $project }?
agents-new-project = Progetto: { $project }
agents-recent = Recenti
agents-folded = { $count ->
    [one] { $count } sessione
   *[other] { $count } sessioni
}
agents-fold-project = Comprimi o espandi il progetto
agents-copy = Copia
agents-copy-message = Copia il messaggio
agents-open-picture = Apri l’immagine
agents-open-picture-failed = Impossibile aprire l’immagine
agents-always-what = Che cosa consente “{ $button }”?
agents-approvals-edits = Modifica liberamente
agents-approvals-edits-detail = Non chiede mai prima di modificare i file del progetto; prima dei comandi sì
agents-never-ask = Non chiedere mai in questa sessione?
agents-never-ask-means = Gli agenti in { $project } potranno eseguire qualsiasi comando e modificare qualsiasi file che puoi modificare tu, senza chiedere.
agents-never-ask-ends = Ciò che le tue regole vietano resta vietato. Vale solo per questa sessione.
agents-place = Dove lavora
agents-place-project = In { $project }
agents-place-project-detail = Modifica direttamente i tuoi file
agents-place-copy = In una copia
agents-place-copy-detail = I tuoi file restano come sono finché non riporti le modifiche
agents-place-from = Da che cosa parte la copia
agents-place-now = Com’è adesso
agents-place-now-on = { $branch }, com’è adesso
agents-place-now-detail = Con quello di cui non hai ancora fatto il commit
agents-copy-on = Lavora in una copia, su { $branch }
agents-copy-bring = Riporta le modifiche
agents-copy-open = Apri la cartella
agents-copy-drop = Butta via la copia…
agents-copy-keep = Tienila
agents-copy-brought = { $count ->
    [one] { $count } file riportato in { $project }
   *[other] { $count } file riportati in { $project }
}
agents-copy-nothing = { $project } ha già tutto
agents-copy-clashes = Non è stato riportato niente
agents-copy-clashes-means = Questi file sono cambiati nella copia e in { $project }, negli stessi punti. Chiedi di unirli nella copia, o modificali tu:
agents-copy-bring-failed = Non è stato possibile riportare le modifiche
agents-copy-busy = La sessione è al lavoro
agents-copy-look-failed = Non è stato possibile leggere la copia
agents-copy-stale = La copia è cambiata da quando l’hai esaminata
agents-copy-drop-failed = Non è stato possibile buttare via la copia
agents-copy-dropped = La copia non c’è più, e la sessione continua in { $project }
agents-copy-drop-ask = Buttare via la copia?
agents-copy-files = { $count ->
    [one] { $count } file modificato è solo nella copia:
   *[other] { $count } file modificati sono solo nella copia:
}
agents-copy-commits = { $count ->
    [one] { $count } commit è solo nella copia:
   *[other] { $count } commit sono solo nella copia:
}
agents-copy-ignored = Spariscono anche i file che git ignora:
agents-copy-drop-means = Non si può annullare. La conversazione resta.
agents-copy-drop-do = Butta via
agents-clear = Cancella
agents-choose = Scegli
agents-copied = Copiato
agents-scroll = Scorri
agents-models-failed = Impossibile caricare i modelli
agents-question-of = Domanda { $nth } di { $count }
agents-goal = Obiettivo…
agents-goal-clear = Togli l’obiettivo
agents-goal-ask = Che cosa deve raggiungere questa sessione?
agents-goal-means = L’agente lavora finché non è raggiunto. Ogni volta che ha finito, un modello controlla l’obiettivo, fino a { $count } volte dopo il tuo ultimo messaggio, e dice che cosa manca.
agents-goal-set = Imposta l’obiettivo
agents-goal-not-set = Impossibile impostare l’obiettivo
agents-goal-not-cleared = Impossibile togliere l’obiettivo
agents-goal-line = Obiettivo: { $goal }
agents-goal-open = Non ancora raggiunto
agents-goal-met = Raggiunto
agents-goal-asks = Fermo: ha bisogno di te
agents-goal-cancelled = Fermato da te
agents-goal-failed = Fermato da un errore
agents-goal-spent = Fermo: ancora non raggiunto
agents-goal-unjudged = Fermo: impossibile controllare l’obiettivo
agents-goal-resumes = Con il tuo prossimo messaggio continua.
agents-goal-rounds = { $count ->
    [one] controllato una volta
   *[other] controllato { $count } volte
}
agents-judging = Controlla l’obiettivo
