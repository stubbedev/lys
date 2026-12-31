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
       *[other] { $count } agenda’s heten { $name }; noem er een bij zijn id
    }
calendar-error-no-event = geen afspraak in de komende { $days } dagen heet { $name }
calendar-error-no-call = geen afspraak in de komende { $days } dagen heeft een gesprek
calendar-error-no-call-called = geen afspraak met een gesprek in de komende { $days } dagen heet { $name }
calendar-error-not-time = { $value } is geen tijd zoals 2026-03-04, today of 2026-03-04T15:30
calendar-param-calendar = De naam of de id van een agenda
calendar-label-from = Bewaard in
calendar-error-no-usual = er is geen agenda voor iets nieuws; noem er een
calendar-error-one-place = een agenda staat op één plek: geef een map, een adres of een account
calendar-param-times = Welke keren van een terugkerende afspraak: deze, deze en latere, of alle

## list
calendar-list = Toon de agenda’s
calendar-list-help = Een agenda wordt door lys-calendar alleen bewaard, in een map met .ics-bestanden, op een adres op het web of op de server van een account.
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

## search
calendar-search = Zoek afspraken op de woorden erin
calendar-search-help = Woorden worden gevonden op hoe ze beginnen. Van een terugkerende afspraak wordt de volgende keer getoond.
calendar-search-words = De woorden om te zoeken
calendar-search-empty = Geen afspraak bevat deze woorden.

## add
calendar-add = Voeg een agenda toe
calendar-add-help = Zonder map, adres of account wordt de agenda alleen op deze computer bewaard.
calendar-add-example-1 = toon een map met .ics-bestanden en schrijf erin
calendar-add-example-2 = toon een agenda op het web
calendar-add-name = Hoe de agenda heet
calendar-add-folder = De map met .ics-bestanden om te tonen
calendar-add-url = Het adres op het web om de agenda van te lezen
calendar-add-account = Het account om de agenda op te maken, bij zijn id

## remove
calendar-remove = Verwijder een agenda
calendar-remove-help = Een agenda op deze computer wordt met zijn afspraken verwijderd, en een van een account ook op de server. Een map en een adres blijven zoals ze zijn.
calendar-remove-confirm = De agenda { $name } verwijderen?
calendar-remove-originals = Verwijder ook de originelen van taken die je in een document of een chat zijn toegewezen; die zijn niet terug te halen
calendar-remove-originals-confirm = De agenda { $name } verwijderen, met de originelen in documenten en chats van taken die je zijn toegewezen? Die zijn niet terug te halen.
calendar-removed = Verwijderd

## sync
calendar-sync = Synchroniseer de agenda’s nu

## new
calendar-create = Voeg een afspraak toe met woorden
calendar-create-help = Een dag, een tijd, een plaats en de herhaling worden begrepen. Niemand wordt uitgenodigd.
calendar-create-example = voeg een lunch op vrijdag toe
calendar-create-words = Wat, wanneer en waar
calendar-create-calendar = De agenda om hem aan toe te voegen, de gebruikelijke als niets opgegeven is

## edit
calendar-edit = Wijzig een afspraak van de komende { $days } dagen
calendar-edit-help = Alleen wat opgegeven is verandert. De woorden worden gelezen als die van een nieuwe afspraak: een dag, een tijd, een plaats en de herhaling veranderen die, en de rest is zijn nieuwe naam. Op een andere dag houdt hij zijn tijd, en hij duurt even lang als eerst. Van een terugkerende afspraak verandert alleen de volgende keer, tenzij iets anders opgegeven is.
calendar-edit-example-1 = een lunch en de latere naar vrijdag een uur verplaatsen
calendar-edit-example-2 = een afspraak zonder plaats in een andere agenda zetten
calendar-edit-words = Wat anders moet worden: een nieuwe naam, een dag, een tijd, een plaats
calendar-edit-calendar = De agenda om hem naar te verplaatsen, met al zijn keren
calendar-edit-tell = Wie over de wijziging te vertellen; niet niemand waar de server van de agenda de gasten zelf inlicht
calendar-error-one-time = de herhaling verandert niet voor één keer: geef { $flag } later of all op

## answer
calendar-answer = Beantwoord een uitnodiging
calendar-answer-help = De organisator hoort het per e-mail.
calendar-answer-reply = Wat te antwoorden
calendar-answer-comment = Wat de organisator te vertellen

## delete
calendar-delete = Verwijder een afspraak van de komende { $days } dagen
calendar-delete-help = Van een terugkerende afspraak wordt alleen de volgende keer verwijderd, tenzij iets anders opgegeven is.
calendar-delete-tell = Wie te vertellen dat de afspraak niet doorgaat; niet niemand waar de server van de agenda de gasten zelf inlicht
calendar-delete-confirm = { $name } verwijderen?

## problems
calendar-label-problem = Probleem
calendar-label-reason = Reden
calendar-problems = De wijzigingen tonen die niet zijn doorgevoerd
calendar-problems-help = Een server kan een wijziging weigeren, en een bericht aan gasten kan mislukken. Zowel afspraken als taken worden getoond.
calendar-problems-empty = Alle wijzigingen zijn doorgevoerd.
calendar-problem-refused = De server heeft deze wijziging niet geaccepteerd.
calendar-problem-unsent = Het bericht hierover kon niet worden verzonden.
calendar-problem-copied = Dit is op twee plaatsen gewijzigd, en beide zijn bewaard.
calendar-problem-revived = Dit is elders verwijderd nadat het hier was gewijzigd, en is terug.
calendar-problem-restored = Dit is elders gewijzigd nadat het hier was verwijderd, en is terug.

## settle
calendar-settle = Een wijziging afhandelen die niet is doorgevoerd
calendar-settle-help = De afspraak of taak is zoals op de server zodra de wijziging is vervallen, en een bericht wordt niet verzonden.
calendar-settle-problem = De naam van de afspraak of taak, of de id van het probleem
calendar-settle-how = Wat te doen: opnieuw verzenden of laten vervallen
calendar-error-no-problem = geen wijziging van { $name } wacht op afhandeling
calendar-error-several-problems =
    { $count ->
       *[other] { $count } wijzigingen van { $name } zijn niet doorgevoerd; noem er een met zijn id
    }
calendar-error-no-retry = van { $name } is er niets opnieuw te verzenden; laat het vervallen
