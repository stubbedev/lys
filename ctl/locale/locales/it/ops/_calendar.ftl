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
       *[other] { $count } calendari si chiamano { $name }; indicane uno con la sua cartella
    }
calendar-error-no-event = nessun evento dei prossimi { $days } giorni si chiama { $name }
calendar-error-no-call = nessun evento dei prossimi { $days } giorni ha una chiamata
calendar-error-no-call-called = nessun evento con chiamata dei prossimi { $days } giorni si chiama { $name }
calendar-error-not-time = { $value } non è un momento come 2026-03-04, today o 2026-03-04T15:30

## list
calendar-list = Elenca i calendari
calendar-list-help = I calendari sono cartelle di file .ics, che vdirsyncer e altri riempiono. Le impostazioni dell’orologio dicono quali mostra il desktop.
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
