### lys-files

files-title = File
files-new-tab = Nuova scheda
files-open = Apri
files-open-in-new-tab = Apri in una nuova scheda
files-open-with = Apri con
files-no-apps = Nessuna app apre questi file
files-cut = Taglia
files-copy = Copia
files-paste = Incolla
files-rename = Rinomina
files-trash = Sposta nel cestino
files-delete = Elimina definitivamente
files-new-folder = Nuova cartella
files-new-file = Nuovo file
files-folder-name = Nome della cartella
files-file-name = Nome del file
files-create = Crea
files-terminal = Apri un terminale qui
files-copy-path = Copia percorso
files-properties = Proprietà
files-selection = Selezione
files-select-all = Seleziona tutto
files-select-none = Deseleziona tutto
files-restore = Ripristina
files-empty-trash = Svuota cestino
files-undo = Annulla
files-cancel = Annulla
files-close = Chiudi
files-close-running-title = { $count ->
    [one] Un’operazione è ancora in corso
   *[other] { $count } operazioni sono ancora in corso
}
files-close-running-body = Chiudendo la finestra si annulla ciò che non è finito.
files-keep-open = Tieni aperta
files-stop-and-close = Annulla e chiudi
files-skip = Salta
files-keep-both = Mantieni entrambi
files-replace = Sostituisci
files-conflict-title = { $name } è già in { $folder }
files-conflict-file = Sostituire il file esistente, mantenerli entrambi o saltare questo?
files-conflict-folder = Sostituire la cartella esistente con tutto il suo contenuto, mantenerle entrambe o saltare questa?
files-conflict-all = Fai lo stesso per ogni conflitto
files-delete-title = { $count ->
    [one] Eliminare { $name } definitivamente?
   *[other] Eliminare { $count } elementi definitivamente?
}
files-delete-body = L’operazione non può essere annullata.
files-delete-no-trash-body = Una posizione di rete non ha un cestino: i file vengono eliminati definitivamente. L’operazione non può essere annullata.
files-delete-confirm = Elimina
files-empty-title = Svuotare il cestino?
files-progress-copy = Copia di { $done } su { $of }
files-progress-move = Spostamento di { $done } su { $of }
files-progress-delete = Eliminazione di { $done } su { $of }
files-progress-trash = Spostamento nel cestino di { $done } su { $of }
files-progress-empty = Svuotamento del cestino: { $done } su { $of }
files-progress-undo = Annullamento: { $done } su { $of }
files-progress-redo = Ripristino: { $done } di { $of }
files-copy-failed = Non è stato possibile copiare tutti i file
files-move-failed = Non è stato possibile spostare tutti i file
files-delete-failed = Non è stato possibile eliminare tutti i file
files-trash-failed = Non è stato possibile spostare tutti i file nel cestino
files-empty-failed = Non è stato possibile svuotare il cestino
files-undo-failed = Non è stato possibile annullare l’ultima modifica
files-redo-failed = Impossibile ripetere la modifica
files-extract-here = Estrai qui
files-extract-to = Estrai in { $name }/
files-compress = Comprimi
files-progress-extract = Estrazione di { $name }
files-progress-compress = Compressione in { $name }
files-extract-failed = Non è stato possibile estrarre { $name }
files-extract-unsupported = { $name } è in un formato che non si può estrarre
files-extract-corrupt = { $name } è danneggiato e non è stato estratto
files-extract-unsafe = { $name } scriverebbe fuori dalla sua cartella e non è stato estratto
files-extract-no-space = Non c’è abbastanza spazio libero per estrarre { $name }
files-extract-bomb = { $name } si espande ben oltre ciò che contiene e non è stato estratto
files-compress-failed = Non è stato possibile creare { $name }
files-browse = Sfoglia il contenuto
files-progress-browse = Apertura di { $name }
files-extract = Estrai
files-password = Password
files-password-title = { $name } è cifrato
files-password-wrong = La password di { $name } è errata
files-password-body = Inserisci la sua password per estrarlo.
files-restore-failed = Non è stato possibile ripristinare tutti i file
files-rename-failed = Non è stato possibile rinominare { $name }
files-create-failed = Non è stato possibile creare { $name }
files-clipboard-failed = Non è stato possibile usare gli appunti
files-paste-empty = Non ci sono file da incollare
files-nothing-to-undo = Non c’è nulla da annullare
files-nothing-to-redo = Non c’è nulla da ripetere
files-missing = { $path } non esiste
files-open-failed = Non è stato possibile aprire { $name }
files-sent-back = { $name } è stato salvato su { $server }
files-send-back-failed = Impossibile salvare { $name } su { $server }
files-conflict-remote-title = { $name } è cambiato su { $server }
files-conflict-remote-body = È cambiato lì da quando è stato aperto. Sostituirlo con la versione salvata qui o tenere quella del server?
files-keep-server = Tieni quella del server
files-close-edits-title = { $count ->
    [one] Un file aperto da un percorso di rete è ancora aperto
   *[other] { $count } file aperti da percorsi di rete sono ancora aperti
}
files-close-edits-body = Chiusa la finestra, le modifiche salvate restano su questo computer e non vengono rinviate.
files-open-with-failed = { $count ->
    [one] { $app } non è riuscito ad aprire { $name }
   *[other] { $app } non è riuscito ad aprire i { $count } elementi
}
files-terminal-failed = Non è stato possibile aprire un terminale
files-properties-failed = Non è stato possibile leggere le proprietà
files-trashed = { $count ->
    [one] { $name } è stato spostato nel cestino
   *[other] { $count } elementi sono stati spostati nel cestino
}
files-prop-title = { $count ->
    [one] { $name }
   *[other] { $count } elementi
}
files-prop-name = Nome
files-prop-type = Tipo
files-prop-location = Posizione
files-prop-size = Dimensione
files-prop-contents = { $size }, { $count ->
    [one] un elemento
   *[other] { $count } elementi
}
files-prop-modified = Modificato
files-prop-permissions = Permessi
files-status-items = { $count ->
    [0] Nessun elemento
    [one] Un elemento
   *[other] { $count } elementi
}
files-status-selected = { $total ->
    [one] Un elemento selezionato
   *[other] { $count ->
        [one] Uno di { $total } elementi selezionato
       *[other] { $count } di { $total } elementi selezionati
    }
}
files-status-size = { $selection } ({ $size })
files-reopen-tab = Riapri scheda chiusa
files-close-tab = Chiudi scheda
