launcher-placeholder-search = Cerca app, finestre, file e altro
launcher-placeholder-filter = Filtra
launcher-placeholder-characters = Cerca caratteri per nome o digita U+2192
launcher-placeholder-query = Cerca
launcher-actions-placeholder = Cerca azioni
launcher-marked-title = { $count ->
    [one] Un file contrassegnato
   *[other] { $count } file contrassegnati
}
launcher-section-answer = Risposta
launcher-section-recent = Recenti
launcher-section-apps = Applicazioni
launcher-section-windows = Finestre aperte
launcher-section-commands = Comandi
launcher-section-links = Link
launcher-section-browser = Browser
launcher-section-settings = Impostazioni
launcher-section-files = File
launcher-section-clipboard = Appunti
launcher-section-emoji = Emoji
launcher-section-characters = Caratteri
launcher-section-vault = Cassaforte
launcher-section-web = Web
launcher-failed = { $what } non riuscito
launcher-files-show-failed = Impossibile mostrare { $what } nel gestore di file
launcher-no-terminal = Nessun emulatore di terminale per eseguire { $what }
launcher-action-open = Apri
launcher-action-run = Esegui
launcher-action-run-in-terminal = Esegui nel terminale
launcher-action-type = Inserisci
launcher-action-copy = Copia
launcher-action-paste = Incolla
launcher-action-copy-url = Copia URL
launcher-action-copy-name = Copia nome
launcher-action-copy-code-point = Copia punto di codice
launcher-action-copy-html-entity = Copia entità HTML
launcher-action-type-skin-tone = Digita { $emoji } ({ $tone })
launcher-skin-tone-light = carnagione chiara
launcher-skin-tone-medium-light = carnagione medio-chiara
launcher-skin-tone-medium = carnagione media
launcher-skin-tone-medium-dark = carnagione medio-scura
launcher-skin-tone-dark = carnagione scura
launcher-skin-tone-not-saved = Nulla è stato digitato: impossibile salvare la carnagione
launcher-action-copy-title = Copia titolo
launcher-action-copy-path = Copia percorso
launcher-action-copy-result = Copia risultato
launcher-action-copy-number = Copia numero
launcher-action-copy-equation = Copia equazione
launcher-action-copy-command = Copia comando
launcher-action-continue = Continua con il risultato
launcher-action-reveal = Mostra nella cartella
launcher-action-open-terminal-here = Apri terminale qui
launcher-action-switch-window = Passa alla finestra
launcher-action-close-window = Chiudi finestra
launcher-action-forget = Dimentica
launcher-action-clear-unpinned = Cancella non fissati
launcher-action-pin = Fissa
launcher-action-unpin = Rimuovi fissaggio
launcher-window-on-workspace = { $class } nello spazio di lavoro { $workspace }
launcher-preview-title = Titolo
launcher-preview-app = App
launcher-preview-workspace = Spazio di lavoro
launcher-preview-type = Tipo
launcher-preview-size = Dimensione
launcher-web-search = Cerca «{ $query }» su { $engine }
launcher-shell-subtitle = Comando della shell
launcher-answer-currency-source = { $amount } { $from } in { $to } · BCE, { $date }
launcher-answer-day-offset = { $time } ({ $sign }{ $days ->
    [one] { $days } giorno
    [many] { $days } giorni
   *[other] { $days } giorni
})
launcher-answer-currency-stale = { $source } ({ $days ->
    [one] di { $days } giorno fa
    [many] di { $days } giorni fa
   *[other] di { $days } giorni fa
})
launcher-answer-time-place = { $day } a { $place }
launcher-answer-days = { $days ->
    [one] { $days } giorno
    [many] { $days } giorni
   *[other] { $days } giorni
}
launcher-system-lock = Blocca schermo
launcher-system-suspend = Sospendi
launcher-system-logout = Termina sessione
launcher-system-reboot = Riavvia
launcher-system-shutdown = Spegni
launcher-system-confirm = Premi Invio per { $what }, Esc per tornare indietro.
launcher-settings-subtitle = Pagina delle impostazioni
launcher-setting-subtitle = Impostazione in { $page }
launcher-clipboard-gone = Quella voce non è più nella cronologia degli appunti
launcher-clipboard-pinned-full = Non c'è più spazio per le voci fissate
launcher-clipboard-pin-failed = Impossibile fissare la voce
launcher-clipboard-unpin-failed = Impossibile sbloccare la voce
launcher-clipboard-pinned = Fissato
launcher-clipboard-image = Immagine · { $mime } · { $size }
launcher-clipboard-other = { $mime } · { $size }
launcher-clipboard-no-files = Nessun file
launcher-clipboard-files = { $count ->
    [one] { $names } ({ $count } file)
   *[other] { $names } ({ $count } file)
}
launcher-clipboard-prompt = appunti
launcher-clipboard-unsupported = Nessuna cronologia degli appunti: il compositor non supporta wlr-data-control.
launcher-picker-clipboard = Cronologia degli appunti
launcher-picker-emoji = Selettore emoji
launcher-picker-characters = Caratteri Unicode
launcher-picker-vault = Cassaforte Bitwarden
launcher-picker-bookmarks = Segnalibri del browser
launcher-picker-visited = Siti più visitati
launcher-picker-processes = Termina processo
launcher-script-argument-required = { $name } è obbligatorio
launcher-footer-select = Seleziona
launcher-footer-actions = Azioni
launcher-footer-complete = Completa
launcher-footer-quick-look = Anteprima rapida
launcher-footer-back = Indietro
launcher-footer-close = Chiudi
launcher-process-subtitle = { $memory } · PID { $pid }
launcher-process-end = Termina { $name }
launcher-process-force = Forza la chiusura di { $name }
launcher-control-dnd-on = Attiva Non disturbare
launcher-control-dnd-off = Disattiva Non disturbare
launcher-control-wifi-on = Attiva il Wi-Fi
launcher-control-wifi-off = Disattiva il Wi-Fi
launcher-control-bluetooth-on = Attiva il Bluetooth
launcher-control-bluetooth-off = Disattiva il Bluetooth
launcher-control-audio = Passa l'audio a { $device }
launcher-control-audio-subtitle = Uscita audio
launcher-control-play = Riproduci
launcher-control-pause = Metti in pausa
launcher-control-next = Traccia successiva
launcher-control-previous = Traccia precedente
launcher-control-screenshot-region = Schermata di un'area
launcher-control-screenshot-output = Schermata dello schermo
launcher-control-screenshot-window = Schermata della finestra
launcher-control-record-start = Avvia registrazione
launcher-control-record-stop = Ferma registrazione
launcher-control-pick-color = Preleva colore
launcher-control-screenshot-text = Copia testo dallo schermo
launcher-control-screenshot-qr = Scansiona codice QR
launcher-control-color-copied = Copiato { $color }
launcher-control-wallpaper = Scegli sfondo
launcher-wallpaper-title = Sfondo
launcher-wallpaper-placeholder = Filtra gli sfondi
launcher-wallpaper-set-on = Imposta su { $monitor }
launcher-wallpaper-set-all = Imposta su tutti gli schermi
launcher-wallpaper-every-display = tutti gli schermi
launcher-wallpaper-none = Nessuna immagine nelle cartelle degli sfondi
launcher-wallpaper-no-match = Nessuno sfondo corrispondente
launcher-wallpaper-not-saved = Lo sfondo è visualizzato ma non salvato
launcher-emoji-none = Nessuna tabella emoji disponibile
launcher-emoji-no-match = Nessuna emoji corrispondente
launcher-section-mail = Posta
launcher-picker-unread-mail = Posta non letta
launcher-mail-compose = Scrivi messaggio
launcher-mail-write-to = Scrivi a { $address }
launcher-mail-new-message = Nuovo messaggio
launcher-placeholder-recipient = Nome o indirizzo del destinatario
launcher-mail-unread = Non letto
launcher-mail-from = Da
launcher-mail-date = Data
launcher-mail-account = Account
launcher-mail-gone = Quel messaggio non esiste più
launcher-mail-client-missing = Il client di posta, lys-mail, non è installato
launcher-mail-client-failed = Impossibile raggiungere il client di posta
launcher-mail-archived = Archiviato
launcher-mail-trashed = Spostato nel cestino
launcher-mail-marked-read = Segnato come letto
launcher-mail-marked-unread = Segnato come non letto
launcher-mail-flagged = Contrassegnato
launcher-mail-unflagged = Contrassegno rimosso
launcher-mail-undo = Annulla
launcher-mail-attachments-title = Allegati di { $subject }
launcher-action-open-in-mail = Apri in Posta
launcher-action-reply = Rispondi
launcher-action-reply-all = Rispondi a tutti
launcher-action-forward = Inoltra
launcher-action-archive = Archivia
launcher-action-trash = Sposta nel cestino
launcher-action-mark-read = Segna come letto
launcher-action-mark-unread = Segna come non letto
launcher-action-flag = Contrassegna
launcher-action-unflag = Rimuovi contrassegno
launcher-action-attachments = Allegati
launcher-action-send-by-mail = Invia per posta
