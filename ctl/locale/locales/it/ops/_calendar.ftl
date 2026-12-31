### lysctl calendar

calendar-summary = Gli eventi dei calendari, e le loro chiamate
calendar-service = il servizio del calendario
calendar-param-event = Il nome o l’uid di un evento
calendar-label-calendar = Calendario
calendar-label-when = Quando
calendar-label-event = Evento
calendar-label-location = Luogo
calendar-label-call = Chiamata
calendar-label-link = Link
calendar-label-attendees = Partecipanti
calendar-nothing = niente nei prossimi { $days } giorni
calendar-error-no-calendar = nessun calendario si chiama { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } calendari si chiamano { $name }; indicane uno con il suo id
    }
calendar-error-no-event = nessun evento dei prossimi { $days } giorni si chiama { $name }
calendar-error-no-call = nessun evento dei prossimi { $days } giorni ha una chiamata
calendar-error-no-call-called = nessun evento con chiamata dei prossimi { $days } giorni si chiama { $name }
calendar-error-not-time = { $value } non è un momento come 2026-03-04, today o 2026-03-04T15:30
calendar-param-calendar = Il nome o l’id di un calendario
calendar-label-from = Tenuto in
calendar-error-no-usual = non c’è un calendario per qualcosa di nuovo; indicane uno
calendar-error-one-place = un calendario sta in un solo posto: indica una cartella, un indirizzo o un account
calendar-param-times = Quali volte di un evento che si ripete: questa, questa e le successive, o tutte

## list
calendar-list = Elenca i calendari
calendar-list-help = Un calendario è tenuto dal solo lys-calendar, in una cartella di file .ics, a un indirizzo sul web o sul server di un account.
calendar-list-empty = Nessun calendario è configurato.

## events
calendar-events = Elenca gli eventi della prossima settimana, o di altri giorni
calendar-events-help = Un momento è un giorno come 2026-03-04, today, tomorrow o yesterday, o un minuto come 2026-03-04T15:30. Ogni ricorrenza di un evento che si ripete viene elencata.
calendar-events-example-1 = elenca gli eventi di oggi
calendar-events-example-2 = elenca un mese di un calendario
calendar-events-from = Quando iniziare, adesso se non indicato
calendar-events-until = Quando fermarsi, dopo l’intera giornata se è un giorno; una settimana dopo l’inizio se non indicato
calendar-events-calendar = Il nome dell’unico calendario da elencare
calendar-events-empty = Non ci sono eventi.

## show
calendar-show = Mostra per intero un evento dei prossimi { $days } giorni
calendar-show-help = Di un evento che si ripete mostra la prima ricorrenza non ancora passata.

## next
calendar-next = Stampa l’evento che inizia per primo
calendar-next-help = Gli eventi che durano giornate intere vengono tralasciati.

## join
calendar-join = Apri la chiamata dell’evento in corso o del prossimo
calendar-join-help = Trova i link di Google Meet, Microsoft Teams, Zoom e Jitsi Meet in un evento.
calendar-join-event = Il nome o l’uid di un evento con chiamata

## watch
calendar-watch = Stampa l’evento che inizia per primo, ora e quando cambia

## search
calendar-search = Trova eventi dalle loro parole
calendar-search-help = Le parole si trovano da come iniziano. Di un evento che si ripete viene mostrata la prossima volta.
calendar-search-words = Le parole da cercare
calendar-search-empty = Nessun evento contiene queste parole.

## add
calendar-add = Aggiungi un calendario
calendar-add-help = Senza cartella, indirizzo o account, il calendario è tenuto solo su questo computer.
calendar-add-example-1 = mostra una cartella di file .ics e scrivi in essa
calendar-add-example-2 = mostra un calendario sul web
calendar-add-name = Come chiamare il calendario
calendar-add-folder = La cartella di file .ics da mostrare
calendar-add-url = L’indirizzo sul web da cui leggere il calendario
calendar-add-account = L’account su cui creare il calendario, con il suo id

## remove
calendar-remove = Rimuovi un calendario
calendar-remove-help = Un calendario tenuto su questo computer viene eliminato con i suoi eventi, e quello di un account anche sul suo server. Una cartella e un indirizzo restano come sono.
calendar-remove-confirm = Rimuovere il calendario { $name }?
calendar-remove-originals = Elimina anche gli originali delle attività che ti sono state assegnate in un documento o in una chat, che non si possono recuperare
calendar-remove-originals-confirm = Rimuovere il calendario { $name } ed eliminare gli originali, nei documenti e nelle chat, delle attività che ti sono state assegnate? Quelli non si possono recuperare.
calendar-removed = Rimosso

## sync
calendar-sync = Sincronizza i calendari adesso

## new
calendar-create = Aggiungi un evento a parole
calendar-create-help = Vengono capiti un giorno, un’ora, un luogo e la ripetizione. Nessuno viene invitato.
calendar-create-example = aggiungi un pranzo venerdì
calendar-create-words = Che cosa, quando e dove
calendar-create-calendar = Il calendario a cui aggiungerlo, quello abituale se non indicato

## edit
calendar-edit = Modifica un evento dei prossimi { $days } giorni
calendar-edit-help = Cambia solo ciò che è indicato. Le parole sono lette come quelle di un nuovo evento: un giorno, un’ora, un luogo e la ripetizione cambiano questi, e il resto è il suo nuovo nome. In un altro giorno mantiene la sua ora, e dura quanto prima. Di un evento che si ripete cambia solo la prossima volta, salvo diversa indicazione.
calendar-edit-example-1 = spostare un pranzo e i successivi a venerdì all’una
calendar-edit-example-2 = lasciare un evento senza luogo, in un altro calendario
calendar-edit-words = Che cosa deve cambiare: un nuovo nome, un giorno, un’ora, un luogo
calendar-edit-calendar = Il calendario in cui spostarlo, con tutte le sue volte
calendar-edit-tell = A chi dire della modifica; non a nessuno dove il server del calendario avvisa da sé gli invitati
calendar-error-one-time = la ripetizione non si cambia per una sola volta: indicare { $flag } later o all

## answer
calendar-answer = Rispondi a un invito
calendar-answer-help = Chi organizza viene avvisato per posta.
calendar-answer-reply = Che cosa rispondere
calendar-answer-comment = Che cosa dire a chi organizza

## delete
calendar-delete = Elimina un evento dei prossimi { $days } giorni
calendar-delete-help = Di un evento che si ripete viene eliminata solo la prossima volta, salvo diversa indicazione.
calendar-delete-tell = A chi dire che l’evento è annullato; non a nessuno dove il server del calendario avvisa da sé gli invitati
calendar-delete-confirm = Eliminare { $name }?

## problems
calendar-label-problem = Problema
calendar-label-reason = Motivo
calendar-problems = Elenca le modifiche che non sono andate a buon fine
calendar-problems-help = Un server può rifiutare una modifica, e un messaggio agli invitati può fallire. Sono elencati sia eventi sia attività.
calendar-problems-empty = Tutte le modifiche sono andate a buon fine.
calendar-problem-refused = Il server non ha accettato questa modifica.
calendar-problem-unsent = Non è stato possibile inviare il messaggio.
calendar-problem-copied = È stato modificato in due posti, ed entrambi sono conservati.
calendar-problem-revived = È stato eliminato altrove dopo essere stato modificato qui, ed è tornato.
calendar-problem-restored = È stato modificato altrove dopo essere stato eliminato qui, ed è tornato.

## settle
calendar-settle = Risolvi una modifica che non è andata a buon fine
calendar-settle-help = L’evento o l’attività è come sul server quando la modifica è scartata, e un messaggio non viene inviato.
calendar-settle-problem = Il nome dell’evento o dell’attività, o l’id del problema
calendar-settle-how = Che cosa fare: inviare di nuovo o scartare
calendar-error-no-problem = nessuna modifica di { $name } attende di essere risolta
calendar-error-several-problems =
    { $count ->
       *[other] { $count } modifiche di { $name } non sono andate a buon fine; indicane una con il suo id
    }
calendar-error-no-retry = non c’è nulla da inviare di nuovo di { $name }; scartalo
