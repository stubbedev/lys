### lys-mail-client

mail-title = Posta
mail-folders = Cartelle
mail-messages = Messaggi
mail-unified-inbox = Tutte le posta in arrivo
mail-folder-inbox = Posta in arrivo
mail-folder-drafts = Bozze
mail-folder-sent = Inviati
mail-folder-archive = Archivio
mail-folder-junk = Indesiderata
mail-folder-trash = Cestino
mail-account-offline = Non in linea
mail-account-syncing = Sincronizzazione
mail-account-failed = Non riuscito
mail-account-sign-in = Accesso necessario
mail-unread-count = { $count ->
    [one] Uno non letto
   *[other] { $count } non letti
}
mail-thread-count = { $count ->
    [one] Un messaggio
   *[other] { $count } messaggi
}
mail-unread = Non letto
mail-has-attachments = Con allegati
mail-flagged = Contrassegnato
mail-unknown-sender = Mittente sconosciuto
mail-no-subject = (nessun oggetto)
mail-view-threaded = Raggruppa i messaggi per conversazione
mail-sync = Controlla la nuova posta
mail-sync-failed = Non è stato possibile controllare la posta
mail-loading = Caricamento…
mail-folder-syncing = Sincronizzazione…
mail-folder-syncing-detail = I messaggi compariranno qui non appena la prima sincronizzazione dell’account raggiungerà questa cartella.
mail-load-failed = Non è stato possibile caricare i messaggi
mail-load-failed-detail = Controlla che l’account sia in linea e riprova.
mail-unavailable = La posta non è in esecuzione
mail-unavailable-detail = Il servizio lys-mail non è raggiungibile.
mail-no-accounts = Nessun account di posta
mail-no-accounts-detail = Aggiungi un account in Account nelle Impostazioni.
mail-empty-folder = Nessun messaggio
mail-empty-folder-detail = La posta che arriva o viene spostata qui compare in questo elenco.
mail-empty-offline = { $account } non è in linea, quindi potrebbe esserci posta più recente. Controlla la connessione di rete e riprova.
mail-empty-failed = { $account } non riesce a ricevere la posta, quindi potrebbe essercene di più recente. La barra laterale dice perché.
mail-empty-sign-in = { $account } non riceverà nuova posta finché non accedi. Accedi in Account, nelle Impostazioni.
mail-search-empty = Nessun messaggio corrisponde a «{ $terms }»
mail-search-empty-detail = Prova con meno parole o con altre.
mail-no-message = Nessun messaggio selezionato
mail-message-failed = Non è stato possibile mostrare il messaggio
mail-message-too-large = Il messaggio è troppo grande per essere mostrato
mail-message-gone = Questo messaggio non esiste più
mail-envelope-from = Da: { $who }
mail-envelope-to = A: { $who }
mail-envelope-date = Data: { $when }
mail-envelope-subject = Oggetto: { $subject }
mail-try-again = Riprova
mail-open-settings = Apri Impostazioni
mail-settings-failed = Non è stato possibile aprire le Impostazioni
mail-open-raw = Apri il messaggio grezzo
mail-attachments = Allegati
mail-attachment-open = Apri { $name } ({ $size })
mail-attachment-look = Anteprima di { $name }
mail-attachment-failed = Non è stato possibile aprire { $name }

mail-action-failed = L’azione non è riuscita
mail-undo-failed = Non è stato possibile annullare l’azione
mail-marked-read = { $count ->
    [one] Un messaggio segnato come letto
   *[other] { $count } messaggi segnati come letti
}
mail-marked-unread = { $count ->
    [one] Un messaggio segnato come non letto
   *[other] { $count } messaggi segnati come non letti
}
mail-flagged-done = { $count ->
    [one] Un messaggio contrassegnato
   *[other] { $count } messaggi contrassegnati
}
mail-unflagged-done = { $count ->
    [one] Tolto il contrassegno a un messaggio
   *[other] Tolto il contrassegno a { $count } messaggi
}
mail-archived = { $count ->
    [one] Un messaggio archiviato
   *[other] { $count } messaggi archiviati
}
mail-trashed = { $count ->
    [one] Un messaggio spostato nel cestino
   *[other] { $count } messaggi spostati nel cestino
}
mail-moved = { $count ->
    [one] Un messaggio spostato
   *[other] { $count } messaggi spostati
}
mail-deleted = { $count ->
    [one] Un messaggio eliminato
   *[other] { $count } messaggi eliminati
}
mail-delete-title = { $count ->
    [one] Eliminare definitivamente questo messaggio?
   *[other] Eliminare definitivamente { $count } messaggi?
}
mail-delete-body = Vengono tolti dal server e non si possono recuperare.
mail-delete = Elimina
mail-move-title = Sposta in una cartella
mail-cancel = Annulla
mail-undo = Annulla
mail-search = Cerca nella posta
mail-search-title = Ricerca: { $terms }
mail-filters-focus = Filtra i messaggi
mail-filters-clear = Rimuovi i filtri
mail-filter = Filtra
mail-filter-all = Letti e non letti
mail-filter-any-time = Qualsiasi data
mail-view-flat-on = Messaggi uno per uno
mail-show-message = Apri messaggio
mail-copy-address = Copia indirizzo
mail-write-to = Nuovo messaggio a { $who }
mail-attachment-copy = Copia { $name }
mail-copy-failed = Impossibile copiare negli appunti
mail-filter-unread = Non letti
mail-filter-read = Letti
mail-filter-flagged = Contrassegnati
mail-filter-attachments = Con allegati
mail-filter-today = Oggi
mail-filter-week = Ultimi 7 giorni
mail-filter-older = Meno recenti
mail-filter-empty = Nessun messaggio corrisponde ai filtri
mail-filter-empty-detail = Disattiva un filtro per vederne altri.
mail-archive = Archivia
mail-trash = Sposta nel cestino
mail-toggle-read = Segna come letto o non letto
mail-toggle-flag = Contrassegna o togli il contrassegno
mail-move = Sposta in una cartella…
mail-copy-link = Copia link
mail-link-copied = Link copiato
mail-no-link = Questo messaggio è stato inviato senza identificativo, quindi non può essere collegato
mail-add-to-calendar = Aggiungi al calendario…
mail-make-todo = Crea un’attività…
mail-calendar-failed = Non è stato possibile aprire il Calendario
mail-more = Altre azioni
mail-picked = { $count ->
    [one] Uno selezionato
   *[other] { $count } selezionati
}
mail-mark-read = Segna come letto
mail-mark-unread = Segna come non letto
mail-flag = Contrassegna
mail-unflag = Togli il contrassegno
mail-select-all = Seleziona tutti i messaggi
mail-select-also = Aggiungi o togli il messaggio al cursore
mail-select-none = Seleziona un solo messaggio
mail-move-nowhere = Gli account di questi messaggi non hanno altre cartelle in comune

mail-compose-new = Nuovo messaggio
mail-compose-title = Nuovo messaggio
mail-compose-text = Testo del messaggio
mail-compose-send = Invia
mail-compose-send-tooltip = Invia il messaggio
mail-compose-attach = Allega
mail-compose-attach-tooltip = Allega file
mail-compose-remove = Rimuovi { $name }
mail-compose-show-inline = Mostra { $name } nel testo
mail-compose-cc-tooltip = Aggiungi destinatari in Cc
mail-compose-bcc-tooltip = Aggiungi destinatari in Ccn
mail-compose-suggestions = Indirizzi per { $field }
mail-compose-failed = Impossibile aprire il messaggio
mail-compose-no-account = Aggiungi un account di posta nelle Impostazioni per scrivere un messaggio
mail-compose-attach-failed = Impossibile allegare il file
mail-compose-bad-address = Controlla gli indirizzi in { $field }
mail-compose-no-recipient = Aggiungi un destinatario
mail-compose-send-failed = Impossibile inviare il messaggio
mail-compose-sent = Messaggio inviato
mail-compose-sent-incomplete = Messaggio inviato, ma non tutto quello che segue è riuscito
mail-compose-save-failed = Impossibile salvare la bozza
mail-compose-saved = Bozza salvata
mail-compose-saving = Salvataggio…
mail-compose-discard-title = Scartare questo messaggio?
mail-compose-discard-body = Il messaggio e la sua bozza salvata vengono eliminati.
mail-compose-discard = Scarta
mail-compose-discard-tooltip = Eliminare il messaggio e la sua bozza
mail-compose-close-tooltip = Salva la bozza e chiudila
mail-compose-too-large = Gli allegati possono arrivare al massimo a { $size } in tutto
mail-compose-forwarded = Messaggio inoltrato
mail-compose-forward-attach = Allegalo invece come file
mail-compose-forward-remove = Rimuovi il messaggio inoltrato
mail-compose-forward-removed = Messaggio inoltrato rimosso
mail-format = Formattazione
mail-format-bold = Grassetto
mail-format-italic = Corsivo
mail-format-underline = Sottolineato
mail-format-link = Link
mail-format-heading = Titolo
mail-format-bullets = Elenco puntato
mail-format-numbered = Elenco numerato
mail-format-quote = Citazione
mail-format-picture = Inserisci immagini
mail-format-picture-attach = Allega l’immagine come file
mail-field-from = Da
mail-field-to = A
mail-field-cc = Cc
mail-field-bcc = Ccn
mail-field-subject = Oggetto
mail-field-date = Data
mail-forward-header = -------- Messaggio inoltrato --------
mail-reply-attribution = Il { $date }, { $name } ha scritto:
mail-reply = Rispondi
mail-reply-all = Rispondi a tutti
mail-forward = Inoltra

mail-delete-forever = Elimina definitivamente
mail-view-toggle = Passa tra conversazioni e messaggi
mail-sidebar-toggle = Mostra o nascondi la barra laterale
mail-sidebar-show = Mostra la barra laterale
mail-sidebar-hide = Nascondi la barra laterale
mail-escape = Torna a un solo messaggio o chiudi la barra laterale
mail-next-pane = Vai al riquadro successivo
mail-open-row = Apri una conversazione o un account
mail-close-row = Chiudi una conversazione o un account
mail-page-down = Scorri il messaggio in basso
mail-page-up = Scorri il messaggio in alto
mail-accounts = Account…
mail-shortcuts = Scorciatoie da tastiera
mail-keys-messages = Messaggi
mail-keys-writing = Scrittura
mail-keys-navigation = Navigazione
mail-account-fold = Nascondi cartelle
mail-account-unfold = Mostra cartelle
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc: { $who }
mail-header-reading = Da { $who }, { $subject }, { $when }
mail-close = Chiudi

