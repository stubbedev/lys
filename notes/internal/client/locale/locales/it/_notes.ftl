notes-title = Note
notes-text = Testo della nota
notes-untitled = Nota senza titolo
notes-no-more-text = Nessun altro testo

notes-places = Cartelle ed etichette
notes-list = Note
notes-all = Tutte le note
notes-today = Oggi
notes-pinned-list = Fissate
notes-folders = Cartelle
notes-tags = Etichette
notes-top-folder = Nessuna cartella
notes-found = Risultati
notes-count =
    { $count ->
        [one] { $count } nota
       *[other] { $count } note
    }
notes-where = { $folder } · { $when }
notes-is-pinned = fissata

notes-new = Nuova nota
notes-new-from-template = Nuova nota da modello
notes-make-template = Salva come modello
notes-template-made = “{ $title }” ora è un modello
notes-small-window = Apri in una finestra piccola
notes-pin = Fissa o rimuovi
notes-pinned = Nota fissata
notes-unpinned = Nota non più fissata
notes-move = Sposta in una cartella…
notes-moved = Spostata in “{ $folder }”
notes-copy-link = Copia link
notes-link-copied = Link copiato
notes-link-not-copied = Impossibile copiare il link
notes-delete = Elimina nota
notes-deleted = Nota spostata nel cestino
notes-undo = Annulla
notes-redo = Ripeti
notes-undo-gone = Non c’è più nulla da annullare
notes-undo-failed = Impossibile annullare la modifica
notes-more-actions = Altro

notes-copy = Copia
notes-copied = Nota copiata
notes-not-copied = Impossibile copiare la nota
notes-copy-formatted = Copia come testo formattato
notes-copy-markdown = Copia come Markdown
notes-export = Esporta
notes-exported = Esportata in “{ $name }”
notes-exported-without = Esportata in “{ $name }” senza { $pictures }
notes-export-taken = “{ $folder }” contiene già altre immagini con questi nomi
notes-export-failed = Impossibile esportare la nota
notes-export-pdf = PDF
notes-export-page = Pagina web
notes-export-markdown = Markdown

notes-versions = Cronologia
notes-versions-close = Chiudi la cronologia
notes-versions-failed = Impossibile leggere la cronologia
notes-no-versions = Di questa nota non è stato ancora conservato nulla
notes-version-now = Adesso
notes-version-first = Prima versione
notes-version-changed =
    { $count ->
        [0] Solo punteggiatura cambiata
        [one] { $count } parola cambiata
       *[other] { $count } parole cambiate
    }
notes-version-shown = Mostrata: { $version }
notes-show-changes = Mostra modifiche
notes-restore = Ripristina
notes-restored = Ripristinata com’era: { $when }
notes-version-gone = Questa versione non c’è più

notes-add-todo = Aggiungi al calendario
notes-show-person = Mostra chi è
notes-offer-todo = Aggiungi al calendario: { $when }
notes-todo-added = Aggiunta alle tue attività
notes-mention-days = Giorni
notes-mention-people = Persone
notes-mention-events = Eventi
notes-mention-todos = Attività
notes-mention-notes = Note
notes-remind-me = Ricordamelo: { $when }
notes-reminder-added = Ti verrà ricordato: { $when }
notes-todo-not-added = Impossibile aggiungere l’attività al calendario

notes-use-page-title = Usa il titolo della pagina
notes-show-page-card = Mostra come scheda con il titolo della pagina
notes-linked-from = Collegata da
notes-open-note = Apri “{ $title }”

notes-search = Cerca in tutte le note
notes-find-here = Cerca in questa nota
notes-find-next = Risultato successivo
notes-find-previous = Risultato precedente
notes-find-close = Chiudi la ricerca
notes-find-match = { $match } di { $matches }
notes-find-none = Non trovato
notes-replace-with = Sostituisci con
notes-replace = Sostituisci
notes-replace-all = Sostituisci tutto
notes-replaced = { $count ->
    [one] { $count } sostituito
   *[other] { $count } sostituiti
}

notes-new-folder = Nuova cartella
notes-new-folder-in = Nuova cartella in “{ $folder }”
notes-rename-folder = Rinomina cartella
notes-delete-folder = Elimina cartella
notes-create = Crea
notes-rename = Rinomina
notes-folder-made = Cartella “{ $folder }” creata
notes-folder-renamed = Cartella rinominata in “{ $folder }”
notes-folder-deleted = Cartella “{ $folder }” spostata nel cestino
notes-refused-name = Una cartella non può chiamarsi così
notes-refused-hidden = Un nome che inizia con un punto nasconderebbe la cartella
notes-refused-long = Il nome è troppo lungo
notes-refused-exists = Ne esiste già una con questo nome
notes-refused-itself = Una cartella non può stare dentro se stessa
notes-refused-gone = La cartella non c’è più
notes-refused-picture = In quella cartella c’è già un’altra immagine con lo stesso nome

notes-none = Ancora nessuna nota
notes-none-detail = Ciò che scrivi resta qui in semplici file Markdown.
notes-none-today = Oggi non è stato scritto nulla
notes-none-today-detail = Qui compaiono le note modificate oggi.
notes-none-pinned = Nessuna nota fissata
notes-none-pinned-detail = Fissa una nota con { $key } per ritrovarla qui.
notes-none-tagged = Nessuna nota con questa etichetta
notes-none-tagged-detail = Scrivi #etichetta in un punto qualsiasi della nota.
notes-none-in-folder = Questa cartella è vuota
notes-none-in-folder-detail = Trascina le note sulla cartella per spostarle qui.
notes-nothing-found = Nessun risultato
notes-nothing-found-detail = Nessuna nota contiene tutte queste parole.
notes-none-open = Nessuna nota aperta
notes-none-open-detail = Scegline una, o premi { $key } per iniziarne una.

notes-not-saved = Non ancora salvata; si riprova
notes-gone = La nota non c’è più; una modifica la riporta
notes-gone-elsewhere = La nota non c’è più
notes-both-kept = Modificata anche altrove: restano entrambe, e questa ora è una nota a sé
notes-picture-not-kept = Impossibile conservare l’immagine con la nota
notes-no-page-title = Impossibile leggere il titolo della pagina
notes-link-refused = I link di questo tipo non si aprono da una nota
notes-file-program = Il file è un programma, quindi non è stato aperto
notes-file-outside = Il file è fuori dalla cartella delle note, quindi non è stato aperto
notes-file-gone = Il file non c’è più
notes-file-failed = Impossibile aprire il file
notes-show-in-files = Mostra in File
notes-read-failed = Impossibile leggere le note
notes-read-failed-detail = Sono al sicuro nella loro cartella. Rileggile tra un momento.
notes-change-failed = La modifica non è stata fatta
notes-try-again = Riprova
notes-cancel = Annulla
notes-close = Chiudi

notes-icon = Icona…
notes-icon-add = Aggiungi icona
notes-icon-change = Cambia l’icona
notes-icon-search = Cerca icone
notes-icon-emoji = Emoji
notes-icon-symbols = Icone
notes-icon-remove = Rimuovi
notes-icon-given = La nota ha un’icona
notes-icon-removed = L’icona è stata rimossa
notes-write-here = Scrivi, o premi / per altro

notes-meeting-note = Nota di riunione
notes-meeting = Riunione
notes-meeting-people = Con:
notes-meeting-agenda = Ordine del giorno
notes-meeting-notes = Note
notes-meeting-todos = Da fare

notes-settings = Impostazioni…
notes-settings-failed = Non è stato possibile aprire le Impostazioni
notes-shortcuts = Scorciatoie da tastiera
notes-keys-notes = Note
notes-keys-find = Cerca
notes-keys-folders = Cartelle
notes-keys-window = Finestra
notes-sidebar-toggle = Mostra o nascondi la barra laterale
notes-sidebar-show = Mostra barra laterale
notes-sidebar-hide = Nascondi barra laterale
notes-sidebar-close = Chiudi la barra laterale
notes-sidebar-width = Larghezza della barra laterale
notes-alone-toggle = Solo la nota, o anche l’elenco
notes-list-show = Mostra l’elenco
notes-list-hide = Mostra solo la nota
notes-list-width = Larghezza dell’elenco
notes-back = Torna all’elenco
notes-next-pane = Riquadro successivo
notes-read-again = Rileggi le note
