### lysctl calendar

calendar-summary = De afspraken in de agenda’s, en hun gesprekken
calendar-service = de agendaservice
calendar-param-event = De naam of de uid van een afspraak
calendar-label-calendar = Agenda
calendar-label-when = Wanneer
calendar-label-event = Afspraak
calendar-label-location = Locatie
calendar-label-call = Gesprek
calendar-label-link = Link
calendar-label-attendees = Deelnemers
calendar-nothing = niets in de komende { $days } dagen
calendar-error-no-calendar = geen agenda heet { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } agenda’s heten { $name }; noem er een bij zijn map
    }
calendar-error-no-event = geen afspraak in de komende { $days } dagen heet { $name }
calendar-error-no-call = geen afspraak in de komende { $days } dagen heeft een gesprek
calendar-error-no-call-called = geen afspraak met een gesprek in de komende { $days } dagen heet { $name }
calendar-error-not-time = { $value } is geen tijd zoals 2026-03-04, today of 2026-03-04T15:30

## list
calendar-list = Toon de agenda’s
calendar-list-help = Agenda’s zijn mappen met .ics-bestanden, die vdirsyncer en andere vullen. De instellingen van de klok bepalen welke het bureaublad toont.
calendar-list-empty = Er is geen agenda ingesteld.

## events
calendar-events = Toon de afspraken van de komende week, of van andere dagen
calendar-events-help = Een tijd is een dag zoals 2026-03-04, today, tomorrow of yesterday, of een minuut zoals 2026-03-04T15:30. Elk voorkomen van een terugkerende afspraak wordt getoond.
calendar-events-example-1 = toon de afspraken van vandaag
calendar-events-example-2 = toon een maand van één agenda
calendar-events-from = Wanneer te beginnen, nu als niets opgegeven is
calendar-events-until = Wanneer te stoppen, na de hele dag als het een dag is; een week na het begin als niets opgegeven is
calendar-events-calendar = De naam van de enige agenda om te tonen
calendar-events-empty = Er zijn geen afspraken.

## show
calendar-show = Toon een afspraak van de komende { $days } dagen volledig
calendar-show-help = Van een terugkerende afspraak toont het de eerste die nog niet voorbij is.

## next
calendar-next = Toon de afspraak die als volgende begint
calendar-next-help = Afspraken die hele dagen duren, worden weggelaten.

## join
calendar-join = Open het gesprek van de lopende of volgende afspraak
calendar-join-help = Het vindt de links van Google Meet, Microsoft Teams, Zoom en Jitsi Meet in een afspraak.
calendar-join-event = De naam of de uid van een afspraak met een gesprek

## watch
calendar-watch = Toon de afspraak die als volgende begint, nu en wanneer het een andere wordt
