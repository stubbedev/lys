### lysctl mail

mail-summary = La posta degli account: leggerla, archiviarla e inviarla
mail-service = il servizio di posta
mail-client-service = il client di posta
mail-param-account = Il nome, l’indirizzo o l’id di un account
mail-param-any-account = { mail-param-account }; tutti gli account se non indicato
mail-param-message = Il numero di un messaggio, come lo mostrano list e search
mail-param-messages = I numeri dei messaggi, come li mostrano list e search
mail-param-unread = Solo i messaggi non letti
mail-param-flagged = Solo i messaggi contrassegnati
mail-param-attachments = Solo i messaggi con allegati
mail-param-before = Solo i messaggi più vecchi di questo, per riprendere dove è finito un elenco
mail-param-limit = Quanti messaggi elencare al massimo, fino a 500
mail-param-part = La parte di un allegato, come la mostra show
mail-param-any-part = { mail-param-part }; tutti gli allegati se non indicata
mail-param-address = Un indirizzo, semplice o come in «Ann <ann@example.org>»
mail-param-attach = Un file da allegare, tutte le volte che serve
mail-param-text = Cosa scrivere
mail-param-html = Lo stesso come pagina web, per chi legge la posta così; serve comunque anche il testo semplice
mail-param-subject = L’oggetto
mail-param-cc = Un indirizzo a cui inviare una copia, tutte le volte che serve
mail-param-bcc = Un indirizzo a cui inviare una copia senza che gli altri lo vedano, tutte le volte che serve
mail-param-from-identities = L’indirizzo da cui inviare; il primo di identities se non indicato
mail-param-from-original = L’indirizzo da cui inviare; quello a cui è arrivato il messaggio se non indicato
mail-param-reply = Il messaggio a cui questo risponde, alla cui conversazione si unisce
mail-param-replaces = La bozza che questo sostituisce, che viene eliminata con i suoi allegati
mail-param-all = Rispondi a tutti i destinatari del messaggio
mail-label-id = Id
mail-label-error = Errore
mail-label-unread = Non letti
mail-label-role = Ruolo
mail-label-message = Messaggio
mail-label-from = Da
mail-label-to = A
mail-label-cc = Cc
mail-label-bcc = Ccn
mail-label-subject = Oggetto
mail-label-part = Parte
mail-label-attachment = Allegato
mail-no-account = Nessun account di posta è configurato.
mail-looking = in cerca di nuova posta
mail-unread = non letto
mail-flagged = contrassegnato
mail-attachments = allegati
mail-saved = salvato
mail-sent = inviato
mail-opened = aperto nel client di posta
mail-error-no-account = nessun account si chiama { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } account si chiamano { $name }; indicane uno con il suo id
}
mail-error-no-account-set-up = nessun account di posta è configurato
mail-error-which-account = { $count ->
   *[other] ci sono { $count } account; indica quello che intendi
}
mail-error-no-folder = l’account { $account } non ha nessuna cartella chiamata { $name }
mail-error-find-message = trovare il messaggio { $message }
mail-error-follow = seguire { $name }
mail-error-no-attachment = il messaggio { $message } non ha l’allegato { $part }
mail-error-no-attachments = il messaggio { $message } non ha allegati
mail-error-find-folder = trovare la cartella di destinazione
mail-error-save = salvare un allegato
mail-error-save-file = salvare l’allegato { $file }
mail-error-not-one-address = { $value } non è un solo indirizzo
mail-error-html-without-text = un messaggio come pagina web ha bisogno anche del testo semplice, per chi legge la posta così
mail-error-no-identity = nessun account invia da { $address }

## accounts
mail-accounts = Elenca gli account e come sono connessi

## folders
mail-folders = Elenca le cartelle e quanti messaggi non letti contiene ciascuna
mail-folders-empty = Non ci sono cartelle.

## identities
mail-identities = Elenca gli indirizzi da cui si invia la posta
mail-identities-empty = Nessun account invia posta.

## sync
mail-sync = Cerca nuova posta adesso
mail-sync-help = Ritorna appena gli account hanno iniziato a cercare, non quando la posta è arrivata.

## sign-in
mail-sign-in = Inizia l’accesso a un account in un browser
mail-sign-in-help = Mostra l’indirizzo della pagina su cui accedere. L’account si connette una volta fatto lì; accounts ne mostra lo stato.

## watch
mail-watch = Mostra ogni messaggio che arriva
mail-watch-example-1 = mostra un oggetto JSON per riga per ciascuno

## watch-unread
mail-watch-unread = Mostra quanti messaggi non letti contiene una cartella, ogni volta che cambia
mail-watch-unread-help = folders mostra quanti ne contiene ciascuna adesso.

## list
mail-list = Elenca i messaggi più recenti delle caselle di posta in arrivo, o di una cartella
mail-list-folder = Il nome di una cartella, o il suo ruolo, come archive o sent
mail-list-empty = Non ci sono messaggi.
mail-list-example-1 = elenca i messaggi non letti di tutte le caselle in arrivo
mail-list-example-2 = elenca i 50 messaggi più recenti dell’archivio di un account
mail-list-example-3 = elenca i messaggi che seguono l’ultimo di un elenco

## search
mail-search = Elenca i messaggi che contengono certe parole, dal più recente
mail-search-help = Ogni parola deve comparire per intero nel messaggio.
mail-search-words = Cosa cercare
mail-search-empty = Nessun messaggio lo contiene.

## thread
mail-thread = Elenca i messaggi della conversazione di cui fa parte un messaggio
mail-thread-help = Vengono elencati i primi { $limit }.

## show
mail-show = Mostra un messaggio
mail-show-help = Viene mostrato come testo, anche se è stato inviato come pagina web. Un messaggio non letto resta non letto.

## envelope
mail-envelope = Mostra chi ha inviato un messaggio, a chi, quando e su cosa

## display
mail-display = Mostra un messaggio come lo mostra il client di posta, intestazioni comprese
mail-display-help = Gli script vengono rimossi. Le immagini dal web vengono omesse a meno che non vengano richieste, il che segnala al mittente che il messaggio è stato letto.
mail-display-remote = Scarica le immagini dal web

## raw
mail-raw = Mostra un messaggio così come è stato inviato, intestazioni comprese
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = conserva un messaggio come file

## attachment
mail-attachment = Mostra il contenuto di un allegato
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = conserva un allegato come file

## save
mail-save = Salva gli allegati di un messaggio come file
mail-save-help = Un file già presente viene mantenuto, e l’allegato riceve un numero dopo il nome.
mail-save-into = La cartella di destinazione; quella attuale se non indicata
mail-save-empty = Non è stato salvato niente.
mail-save-example-1 = salva lì tutti gli allegati
mail-save-example-2 = salva qui un allegato

## mark
mail-mark = Segna i messaggi come letti, non letti, contrassegnati o non contrassegnati
mail-mark-mark = Come segnarli
mail-mark-example-1 = segna due messaggi come letti
mail-marked-read = { $count ->
    [one] { $count } messaggio segnato come letto
   *[other] { $count } messaggi segnati come letti
}
mail-marked-unread = { $count ->
    [one] { $count } messaggio segnato come non letto
   *[other] { $count } messaggi segnati come non letti
}
mail-marked-flagged = { $count ->
    [one] { $count } messaggio contrassegnato
   *[other] { $count } messaggi contrassegnati
}
mail-marked-unflagged = { $count ->
    [one] contrassegno tolto da { $count } messaggio
   *[other] contrassegno tolto da { $count } messaggi
}

## archive, trash, junk, move
mail-archive = Sposta i messaggi nell’archivio
mail-trash = Sposta i messaggi nel cestino
mail-junk = Sposta i messaggi nella cartella della posta indesiderata
mail-move = Sposta i messaggi in una cartella del loro account
mail-move-folder = Il nome della cartella, come lo mostra folders
mail-move-example-1 = riporta un messaggio nella posta in arrivo
mail-moved = { $count ->
    [one] { $count } messaggio spostato { $folder ->
        [archive] nell’archivio
        [trash] nel cestino
        [junk] nella posta indesiderata
       *[other] in { $folder }
    }
   *[other] { $count } messaggi spostati { $folder ->
        [archive] nell’archivio
        [trash] nel cestino
        [junk] nella posta indesiderata
       *[other] in { $folder }
    }
}

## delete
mail-delete = Elimina i messaggi definitivamente, senza passare dal cestino
mail-delete-confirm = { $count ->
    [one] Eliminare definitivamente { $count } messaggio?
   *[other] Eliminare definitivamente { $count } messaggi?
}
mail-deleted = { $count ->
    [one] { $count } messaggio eliminato
   *[other] { $count } messaggi eliminati
}

## send
mail-send = Invia un messaggio
mail-send-help = Viene inviato così com’è, senza una finestra per rivederlo; compose ne apre una.
mail-send-example-1 = invia un file
mail-send-example-2 = invia il contenuto di un file
mail-send-confirm = Inviare { $subject } a { $to }?

## send-reply
mail-send-reply = Invia una risposta a un messaggio
mail-send-reply-help = Il messaggio viene citato sotto il testo. La risposta viene inviata così com’è, senza una finestra per rivederla; reply ne apre una.
mail-send-reply-example-1 = rispondi a tutti i destinatari del messaggio
mail-send-reply-confirm = Inviare una risposta al messaggio { $message }?
mail-send-reply-confirm-all = Inviare una risposta a tutti i destinatari del messaggio { $message }?

## send-forward
mail-send-forward = Inoltra un messaggio con i suoi allegati
mail-send-forward-help = Il messaggio sta sotto il testo. Viene inviato così com’è, senza una finestra per rivederlo; forward ne apre una.
mail-send-forward-example-1 = passa un messaggio a qualcun altro
mail-send-forward-confirm = Inoltrare il messaggio { $message } a { $to }?

## drafts
mail-drafts = Elenca le bozze, dalla più recente
mail-drafts-empty = Non ci sono bozze.

## draft
mail-draft = Mostra una bozza
mail-draft-help = open la apre nel client di posta, per continuarla.
mail-draft-message = Il numero di una bozza, come lo mostra drafts

## save-draft
mail-save-draft = Conserva un messaggio come bozza, senza inviarlo
mail-save-draft-example-1 = inizia un messaggio da continuare più tardi
mail-save-draft-example-2 = riscrivi una bozza da capo

## compose
mail-compose = Apri un nuovo messaggio nel client di posta
mail-compose-text = Con cosa iniziare il messaggio
mail-compose-example-1 = inizia un messaggio con un file

## open
mail-open = Apri un messaggio nel client di posta
mail-open-help = Una bozza si apre per continuare a scriverla.

## reply
mail-reply = Inizia una risposta nel client di posta

## forward
mail-forward = Inizia a inoltrare un messaggio nel client di posta
