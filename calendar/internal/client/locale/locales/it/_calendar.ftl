calendar-date = { $day } { $month } { $year }
calendar-long-date = { $weekday } { $day } { $month } { $year }
calendar-month = { $month } { $year }
calendar-months = { $from } – { $to } { $year }
calendar-months-years = { $from } { $from-year } – { $to } { $year }
calendar-week-number = Settimana { $number }

calendar-view-choose = Vista
calendar-view-day = Giorno
calendar-view-work-week = Settimana lavorativa
calendar-view-week = Settimana
calendar-view-month = Mese
calendar-view-year = Anno
calendar-view-agenda = Agenda
calendar-view-todos = Attività

calendar-view-show-all = Mostra tutti gli eventi di un giorno intero
calendar-view-show-fewer = Mostra meno eventi di un giorno intero
calendar-all-day = Tutto il giorno
calendar-today = Oggi
calendar-tomorrow = Domani
calendar-yesterday = Ieri
calendar-busy = Occupato
calendar-untitled = Senza titolo
calendar-view-tentative = provvisorio
calendar-view-declined = rifiutato
calendar-view-busy = occupato
calendar-view-no-events = Nessun evento
calendar-view-more = Altri { $shown }
calendar-view-events =
    { $count ->
        [one] { $shown } evento
       *[other] { $shown } eventi
    }
calendar-new-event = Nuovo evento
calendar-previous-month = Mese precedente
calendar-next-month = Mese successivo

calendar-previous = Indietro
calendar-previous-days = 3 giorni precedenti
calendar-next = Avanti
calendar-next-days = 3 giorni successivi
calendar-go-to-date = Vai alla data
calendar-next-pane = Riquadro successivo
calendar-sidebar-toggle = Mostra o nascondi la barra laterale
calendar-sidebar-show = Mostra barra laterale
calendar-sidebar-hide = Nascondi barra laterale
calendar-sidebar-close = Chiudi la barra laterale
calendar-sync = Sincronizza ora
calendar-undo = Annulla
calendar-redo = Ripeti
calendar-declined-toggle = Mostra o nascondi gli eventi rifiutati
calendar-accounts = Account…
calendar-settings = Impostazioni…
calendar-settings-failed = Non è stato possibile aprire le Impostazioni
calendar-shortcuts = Scorciatoie da tastiera
calendar-keys-views = Viste
calendar-keys-days = Giorni
calendar-keys-changes = Modifiche
calendar-keys-window = Finestra

calendar-calendars = Calendari
calendar-kind-local = Su questo computer
calendar-kind-folder = Cartelle
calendar-kind-subscription = Abbonamenti
calendar-kind-online = Online
calendar-kind-contacts = Contatti
calendar-state-offline = Non in linea
calendar-state-syncing = Sincronizzazione
calendar-state-sign-in = Accesso richiesto

calendar-unavailable = Nessun calendario da mostrare
calendar-unavailable-why = Il servizio calendario non ha risposto.
calendar-try-again = Riprova
calendar-cancel = Annulla
calendar-close = Chiudi
calendar-read-failed = Non è stato possibile leggere alcuni giorni.
calendar-offline = Non in linea. Le modifiche saranno inviate al ritorno della connessione.
calendar-offline-waiting =
    { $count ->
        [one] Non in linea. { $count } modifica sarà inviata al ritorno della connessione.
       *[other] Non in linea. { $count } modifiche saranno inviate al ritorno della connessione.
    }
calendar-problems =
    { $count ->
        [one] 1 modifica richiede attenzione
       *[other] { $count } modifiche richiedono attenzione
    }
calendar-problems-show = Mostra
calendar-problem-refused = Il server non ha accettato questa modifica.
calendar-problem-not-deleted = Il server non lo ha eliminato.
calendar-problem-unsent = Non è stato possibile inviare il messaggio.
calendar-problem-copied = È stato modificato in due posti. Ora ci sono entrambi.
calendar-problem-revived = È stato eliminato altrove dopo la tua modifica. È tornato.
calendar-problem-restored = È stato modificato altrove dopo che lo hai eliminato. È tornato.
calendar-problem-drop = Annulla la mia modifica
calendar-problem-do-not-send = Non inviare
calendar-problem-seen = OK
calendar-problem-dropped = La tua modifica è stata annullata
calendar-sync-failed = Impossibile sincronizzare i calendari
calendar-change-failed = Impossibile salvare la modifica
calendar-undo-changed = È stato modificato nel frattempo e non si può annullare
calendar-undo-failed = Impossibile annullare la modifica
calendar-todo-done = Attività completata
calendar-todo-reopened = Attività riaperta

calendar-short-date = { $weekday } { $day } { $month }
calendar-short-date-year = { $weekday } { $day } { $month } { $year }

calendar-event = Evento
calendar-event-title = Titolo
calendar-event-when = Quando
calendar-event-where = Dove
calendar-event-calendar = Calendario
calendar-event-people = Persone
calendar-event-call = Chiamata
calendar-event-note = Nota
calendar-event-reminder = Promemoria
calendar-event-repeat = Ripetizione
calendar-event-link = Link
calendar-event-busy = Mostra come occupato
calendar-event-private = Privato
calendar-event-more = Altro…
calendar-starts-on = Inizia il
calendar-starts-at = Inizia alle
calendar-ends-on = Finisce il
calendar-ends-at = Finisce alle
calendar-join = Partecipa
calendar-add = Aggiungi
calendar-save = Salva
calendar-delete = Elimina
calendar-organizer = Organizza
calendar-answer-accepted = Partecipa
calendar-answer-declined = Non partecipa
calendar-answer-tentative = Forse
calendar-answer-none = Ancora nessuna risposta

calendar-repeat-none = Non si ripete
calendar-repeat-workdays = Ogni giorno feriale
calendar-repeat-custom = Ripetizione propria
calendar-repeat-days =
    { $count ->
        [one] Ogni giorno
       *[other] Ogni { $count } giorni
    }
calendar-repeat-weeks =
    { $count ->
        [one] Ogni settimana
       *[other] Ogni { $count } settimane
    }
calendar-repeat-months =
    { $count ->
        [one] Ogni mese
       *[other] Ogni { $count } mesi
    }
calendar-repeat-years =
    { $count ->
        [one] Ogni anno
       *[other] Ogni { $count } anni
    }
calendar-repeat-on = { $every } di { $days }
calendar-repeat-until = { $every } fino al { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } volta
       *[other] { $every }, { $count } volte
    }

calendar-remind-none = Nessun promemoria
calendar-remind-start = All’inizio
calendar-remind-custom = A un’ora propria
calendar-remind-minutes =
    { $count ->
        [one] { $count } minuto prima
       *[other] { $count } minuti prima
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } ora prima
       *[other] { $count } ore prima
    }
calendar-remind-days =
    { $count ->
        [one] { $count } giorno prima
       *[other] { $count } giorni prima
    }
calendar-remind-day =
    { $count ->
        [0] Il giorno stesso alle { $time }
        [one] Il giorno prima alle { $time }
       *[other] { $count } giorni prima alle { $time }
    }

calendar-ask-save = Salvare le modifiche?
calendar-ask-change = Quali modificare?
calendar-ask-remove = Eliminare l’evento?
calendar-ask-delete = Quali eliminare?
calendar-ask-delete-originals = Eliminare anche l’originale?
calendar-delete-originals-note = { $count ->
    [one] Questa attività ti è stata assegnata in un documento o in una chat. Eliminandola si elimina lì anche l’originale, che non si può recuperare.
   *[other] { $count } di queste attività ti sono state assegnate in un documento o in una chat. Eliminandole si eliminano lì anche gli originali, che non si possono recuperare.
}
calendar-delete-originals = Elimina anche lì
calendar-ask-move-originals = Spostare ed eliminare l’originale?
calendar-move-originals-note = { $count ->
    [one] Questa attività ti è stata assegnata in un documento o in una chat. Spostandola in un altro elenco si elimina lì l’originale, che non si può recuperare.
   *[other] { $count } di queste attività ti sono state assegnate in un documento o in una chat. Spostandole in un altro elenco si eliminano lì gli originali, che non si possono recuperare.
}
calendar-move-originals = Sposta ed elimina lì
calendar-scope-this = Solo questo
calendar-scope-later = Questo e i successivi
calendar-scope-all = Tutti
calendar-tell-guests = Avvisa gli invitati
calendar-server-tells-guests = Il server del calendario avvisa da sé gli invitati.
calendar-server-tells-organizer = Il server del calendario avvisa l’organizzatore che non partecipi.

calendar-no-calendar = Non c’è un calendario a cui aggiungere
calendar-read-only = Questo calendario non può essere modificato
calendar-read-event-failed = Impossibile leggere l’evento
calendar-read-todo-failed = Impossibile leggere l’attività
calendar-event-gone = L’evento non c’è più
calendar-todo-gone = L’attività non c’è più
calendar-event-added = Evento aggiunto
calendar-event-changed = Evento modificato
calendar-event-moved = Evento spostato
calendar-event-deleted = Evento eliminato
calendar-event-kept = Evento non modificato
calendar-event-edit = Modifica

calendar-todo = Attività
calendar-open-message = Apri il messaggio
calendar-open-note = Apri la nota
calendar-open-contact = Apri il contatto
calendar-open-event = Apri l’evento
calendar-open-todo = Apri l’attività
calendar-open-day = Apri il giorno
calendar-open-link = Apri
calendar-todo-new = Nuova attività
calendar-todo-add = Aggiungi un’attività
calendar-todo-day = Giorno
calendar-todo-no-day = Nessun giorno
calendar-todo-time = Ora
calendar-todo-priority = Priorità
calendar-todo-list = Elenco
calendar-todo-added = Attività aggiunta
calendar-todo-changed = Attività modificata
calendar-todo-kept = Attività non modificata
calendar-todo-moved = Attività spostata
calendar-todo-deleted = Attività eliminata
calendar-todos-upcoming = In arrivo
calendar-todos-all = Tutte
calendar-todos-late = In ritardo
calendar-todos-done = Completate
calendar-todos-none = Niente da fare
calendar-todos-none-why = Scrivi qui sopra cosa c’è da fare, con un giorno se ne ha uno.
calendar-todos-none-today = Tutto fatto per oggi
calendar-todos-none-today-why = Non resta nulla. Goditi il resto della giornata.
calendar-todos-none-sifted = Nessun risultato
calendar-todos-none-sifted-why = Togli un filtro qui sopra per vedere di più.
calendar-todos-all-title = Tutte le attività
calendar-todos-show = Mostra nel calendario
calendar-no-list = Non c’è un elenco a cui aggiungere
calendar-priority-none = Nessuna priorità
calendar-priority-high = Priorità alta
calendar-priority-medium = Priorità media
calendar-priority-low = Priorità bassa
calendar-keys-chosen = Evento o attività scelti
calendar-open = Apri
calendar-todo-check = Spunta
calendar-todo-up = Sposta l’attività su
calendar-todo-down = Sposta l’attività giù
calendar-todo-nest = Rendi parte dell’attività sopra
calendar-todo-unnest = Togli dalla sua attività
calendar-arrange = Raggruppa, ordina e filtra
calendar-group = Raggruppa
calendar-sort = Ordina
calendar-sort-placed = Come nell’elenco
calendar-sort-day = Per giorno
calendar-sort-priority = Per priorità
calendar-sort-name = Per nome
calendar-todo-tag = Etichetta
calendar-sift-none = Mostra tutto
calendar-sift-drop = Non filtrare più per { $filter }
calendar-group-nothing = Senza gruppi
calendar-group-list = Per elenco
calendar-group-day = Per giorno
calendar-group-priority = Per priorità
calendar-group-add = Aggiungi un’attività a { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } attività
   *[other] { $count } attività
}
calendar-todos-week = Questa settimana
calendar-todos-later = Più avanti
calendar-todo-parts = { $done } di { $all } parti completate
calendar-todo-set-day = Imposta giorno
calendar-todo-set-priority = Imposta priorità
calendar-todo-set-list = Sposta in un elenco
calendar-todo-choose-day = Scegli un giorno…
calendar-next-week = La prossima settimana
calendar-todo-reopen = Riapri
calendar-todo-fold = Comprimi o espandi
calendar-todo-layout = Passa da elenco a bacheca
calendar-todos-as-list = Elenco
calendar-todos-as-board = Bacheca
calendar-todo-carry = Sposta l’attività nella colonna successiva
calendar-todo-literal = Lascia come testo
calendar-todo-parts-title = Parti
calendar-todo-part-add = Aggiungi una parte

calendar-answer-accept = Accetta
calendar-answer-decline = Rifiuta
calendar-answered-accepted = Invito accettato
calendar-answered-tentative = Hai risposto forse
calendar-answered-declined = Invito rifiutato
calendar-invited-by = { $who } ti invita
calendar-people-suggestions = Persone trovate
calendar-people-remove = Rimuovi { $who }
calendar-people-free = Tutti sono liberi in quel momento
calendar-people-unknown = Non si sa quando { $who } è libero.
calendar-people-unread = “{ $text }” non è un indirizzo e non è stato invitato
calendar-find-time = Trova un orario
calendar-find-time-none = Nessun orario delle prossime due settimane va bene a tutti
calendar-find-time-failed = Impossibile trovare un orario
calendar-repeat-choose = Personalizzata…
calendar-repeat-every = Ogni
calendar-repeat-unit = Unità
calendar-repeat-weekdays = Giorni della settimana
calendar-repeat-month-day = Giorno del mese
calendar-repeat-ends = Termina
calendar-repeat-never = Non termina
calendar-repeat-end-on = Fino al
calendar-repeat-end-after = Numero di volte
calendar-repeat-count = Numero di volte
calendar-repeat-last-day = Ultimo giorno
calendar-repeat-day-number = il giorno { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } è occupato in quel momento.
       *[other] { $who } sono occupati in quel momento.
    }
calendar-unit-days =
    { $count ->
        [one] giorno
       *[other] giorni
    }
calendar-unit-weeks =
    { $count ->
        [one] settimana
       *[other] settimane
    }
calendar-unit-months =
    { $count ->
        [one] mese
       *[other] mesi
    }
calendar-unit-years =
    { $count ->
        [one] anno
       *[other] anni
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] il primo { $weekday }
        [second] il secondo { $weekday }
        [third] il terzo { $weekday }
        [fourth] il quarto { $weekday }
        [fifth] il quinto { $weekday }
       *[last] l’ultimo { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] il primo { $weekday }
        [second] il secondo { $weekday }
        [third] il terzo { $weekday }
        [fourth] il quarto { $weekday }
        [fifth] il quinto { $weekday }
       *[last] l’ultimo { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] la prima { $weekday }
        [second] la seconda { $weekday }
        [third] la terza { $weekday }
        [fourth] la quarta { $weekday }
        [fifth] la quinta { $weekday }
       *[last] l’ultima { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Altro
calendar-keys-files = File e stampa
calendar-print = Stampa…
calendar-print-failed = Impossibile stampare
calendar-import = Importa…
calendar-import-to = A quale calendario aggiungere “{ $name }”?
calendar-file-failed = Impossibile aprire “{ $name }”
calendar-file-unknown = “{ $name }” non è un calendario, una persona o un’e-mail
calendar-dropped = L’elemento rilasciato
calendar-received = L’evento è aggiornato secondo il messaggio
calendar-received-unknown = Riguarda un evento che non è nei tuoi calendari
calendar-export = Esporta…
calendar-export-which = Quale calendario esportare?
calendar-export-failed = Impossibile salvare “{ $name }”
calendar-exported = “{ $name }” salvato
calendar-subscribe-to = Iscriversi a { $address }?
calendar-subscribe = Iscriviti
calendar-subscribed = Iscrizione aggiunta
calendar-find = Cerca
calendar-find-what = Eventi e attività
calendar-find-found = Trovati
calendar-find-none = Nessun risultato
calendar-find-failed = Impossibile cercare
calendar-imported =
    { $count ->
        [one] { $count } evento aggiunto
       *[other] { $count } eventi aggiunti
    }
calendar-sidebar-width = Larghezza della barra laterale
calendar-pick-day = Giorno
calendar-mail-failed = Posta non risponde
