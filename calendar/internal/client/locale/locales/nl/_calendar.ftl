calendar-date = { $day } { $month } { $year }
calendar-long-date = { $weekday } { $day } { $month } { $year }
calendar-month = { $month } { $year }
calendar-months = { $from } – { $to } { $year }
calendar-months-years = { $from } { $from-year } – { $to } { $year }
calendar-week-number = Week { $number }

calendar-view-choose = Weergave
calendar-view-day = Dag
calendar-view-work-week = Werkweek
calendar-view-week = Week
calendar-view-month = Maand
calendar-view-year = Jaar
calendar-view-agenda = Lijst
calendar-view-todos = Taken

calendar-view-show-all = Alle afspraken van de hele dag tonen
calendar-view-show-fewer = Minder afspraken van de hele dag tonen
calendar-all-day = Hele dag
calendar-today = Vandaag
calendar-tomorrow = Morgen
calendar-yesterday = Gisteren
calendar-busy = Bezet
calendar-untitled = Zonder titel
calendar-view-tentative = voorlopig
calendar-view-declined = afgewezen
calendar-view-busy = bezet
calendar-view-no-events = Geen afspraken
calendar-view-more = Nog { $shown }
calendar-view-events =
    { $count ->
        [one] { $shown } afspraak
       *[other] { $shown } afspraken
    }
calendar-new-event = Nieuwe afspraak
calendar-previous-month = Vorige maand
calendar-next-month = Volgende maand

calendar-previous = Terug
calendar-previous-days = Vorige 3 dagen
calendar-next = Verder
calendar-next-days = Volgende 3 dagen
calendar-go-to-date = Naar datum
calendar-next-pane = Volgend deelvenster
calendar-sidebar-toggle = Zijbalk tonen of verbergen
calendar-sidebar-show = Zijbalk tonen
calendar-sidebar-hide = Zijbalk verbergen
calendar-sidebar-close = De zijbalk sluiten
calendar-sync = Nu synchroniseren
calendar-undo = Ongedaan maken
calendar-redo = Opnieuw
calendar-declined-toggle = Afgewezen afspraken tonen of verbergen
calendar-accounts = Accounts…
calendar-settings = Instellingen…
calendar-settings-failed = Instellingen kon niet worden geopend
calendar-shortcuts = Sneltoetsen
calendar-keys-views = Weergaven
calendar-keys-days = Dagen
calendar-keys-changes = Wijzigingen
calendar-keys-window = Venster

calendar-calendars = Agenda’s
calendar-kind-local = Op deze computer
calendar-kind-folder = Mappen
calendar-kind-subscription = Abonnementen
calendar-kind-online = Online
calendar-kind-contacts = Contacten
calendar-state-offline = Offline
calendar-state-syncing = Synchroniseren
calendar-state-sign-in = Aanmelden vereist

calendar-unavailable = Geen agenda’s om te tonen
calendar-unavailable-why = De agendadienst antwoordde niet.
calendar-try-again = Opnieuw proberen
calendar-cancel = Annuleren
calendar-close = Sluiten
calendar-read-failed = Sommige dagen konden niet worden gelezen.
calendar-offline = Offline. Wijzigingen worden verzonden zodra er verbinding is.
calendar-offline-waiting =
    { $count ->
        [one] Offline. { $count } wijziging wordt verzonden zodra er verbinding is.
       *[other] Offline. { $count } wijzigingen worden verzonden zodra er verbinding is.
    }
calendar-problems =
    { $count ->
        [one] 1 wijziging vraagt je aandacht
       *[other] { $count } wijzigingen vragen je aandacht
    }
calendar-problems-show = Tonen
calendar-problem-refused = De server heeft deze wijziging niet geaccepteerd.
calendar-problem-not-deleted = De server heeft dit niet verwijderd.
calendar-problem-unsent = Het bericht hierover kon niet worden verzonden.
calendar-problem-copied = Dit is op twee plaatsen gewijzigd. Je hebt nu beide.
calendar-problem-revived = Dit is elders verwijderd nadat je het had gewijzigd. Het is terug.
calendar-problem-restored = Dit is elders gewijzigd nadat je het had verwijderd. Het is terug.
calendar-problem-drop = Mijn wijziging ongedaan maken
calendar-problem-do-not-send = Niet verzenden
calendar-problem-seen = OK
calendar-problem-dropped = Je wijziging is ongedaan gemaakt
calendar-sync-failed = Kon de agenda’s niet synchroniseren
calendar-change-failed = Kon de wijziging niet opslaan
calendar-undo-changed = Het is sindsdien gewijzigd en kan niet ongedaan worden gemaakt
calendar-undo-failed = Kon de wijziging niet ongedaan maken
calendar-todo-done = Taak afgevinkt
calendar-todo-reopened = Taak heropend

calendar-short-date = { $weekday } { $day } { $month }
calendar-short-date-year = { $weekday } { $day } { $month } { $year }

calendar-event = Afspraak
calendar-event-title = Titel
calendar-event-when = Wanneer
calendar-event-where = Waar
calendar-event-calendar = Agenda
calendar-event-people = Personen
calendar-event-call = Gesprek
calendar-event-note = Notitie
calendar-event-reminder = Herinnering
calendar-event-repeat = Herhaling
calendar-event-link = Link
calendar-event-busy = Als bezet tonen
calendar-event-private = Privé
calendar-event-more = Meer…
calendar-starts-on = Begint op
calendar-starts-at = Begint om
calendar-ends-on = Eindigt op
calendar-ends-at = Eindigt om
calendar-join = Deelnemen
calendar-add = Toevoegen
calendar-save = Opslaan
calendar-delete = Verwijderen
calendar-organizer = Organiseert
calendar-answer-accepted = Komt
calendar-answer-declined = Komt niet
calendar-answer-tentative = Misschien
calendar-answer-none = Nog geen antwoord

calendar-repeat-none = Herhaalt niet
calendar-repeat-workdays = Elke werkdag
calendar-repeat-custom = Eigen herhaling
calendar-repeat-days =
    { $count ->
        [one] Elke dag
       *[other] Elke { $count } dagen
    }
calendar-repeat-weeks =
    { $count ->
        [one] Elke week
       *[other] Elke { $count } weken
    }
calendar-repeat-months =
    { $count ->
        [one] Elke maand
       *[other] Elke { $count } maanden
    }
calendar-repeat-years =
    { $count ->
        [one] Elk jaar
       *[other] Elke { $count } jaar
    }
calendar-repeat-on = { $every } op { $days }
calendar-repeat-until = { $every } tot { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } keer
       *[other] { $every }, { $count } keer
    }

calendar-remind-none = Geen herinnering
calendar-remind-start = Bij het begin
calendar-remind-custom = Op een eigen tijd
calendar-remind-minutes =
    { $count ->
        [one] { $count } minuut ervoor
       *[other] { $count } minuten ervoor
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } uur ervoor
       *[other] { $count } uur ervoor
    }
calendar-remind-days =
    { $count ->
        [one] { $count } dag ervoor
       *[other] { $count } dagen ervoor
    }
calendar-remind-day =
    { $count ->
        [0] Op de dag om { $time }
        [one] De dag ervoor om { $time }
       *[other] { $count } dagen ervoor om { $time }
    }

calendar-ask-save = Wijzigingen opslaan?
calendar-ask-change = Welke wijzigen?
calendar-ask-remove = Afspraak verwijderen?
calendar-ask-delete = Welke verwijderen?
calendar-ask-delete-originals = Ook het origineel verwijderen?
calendar-delete-originals-note = { $count ->
    [one] Deze taak is je toegewezen in een document of een chat. Verwijderen verwijdert daar ook het origineel, dat niet terug te halen is.
   *[other] { $count } van deze taken zijn je toegewezen in een document of een chat. Verwijderen verwijdert daar ook de originelen, die niet terug te halen zijn.
}
calendar-delete-originals = Ook daar verwijderen
calendar-ask-move-originals = Verplaatsen en het origineel verwijderen?
calendar-move-originals-note = { $count ->
    [one] Deze taak is je toegewezen in een document of een chat. Verplaatsen naar een andere lijst verwijdert daar het origineel, dat niet terug te halen is.
   *[other] { $count } van deze taken zijn je toegewezen in een document of een chat. Verplaatsen naar een andere lijst verwijdert daar de originelen, die niet terug te halen zijn.
}
calendar-move-originals = Verplaatsen en daar verwijderen
calendar-scope-this = Alleen deze
calendar-scope-later = Deze en latere
calendar-scope-all = Allemaal
calendar-tell-guests = De gasten inlichten
calendar-server-tells-guests = De server van de agenda licht de gasten zelf in.
calendar-server-tells-organizer = De server van de agenda laat de organisator weten dat je niet komt.

calendar-no-calendar = Er is geen agenda om aan toe te voegen
calendar-read-only = Deze agenda kan niet worden gewijzigd
calendar-read-event-failed = Kon de afspraak niet lezen
calendar-read-todo-failed = Kon de taak niet lezen
calendar-event-gone = De afspraak is er niet meer
calendar-todo-gone = De taak is er niet meer
calendar-event-added = Afspraak toegevoegd
calendar-event-changed = Afspraak gewijzigd
calendar-event-moved = Afspraak verplaatst
calendar-event-deleted = Afspraak verwijderd
calendar-event-kept = Afspraak niet gewijzigd
calendar-event-edit = Bewerken

calendar-todo = Taak
calendar-open-message = Bericht openen
calendar-open-note = Notitie openen
calendar-open-contact = Contact openen
calendar-open-event = Afspraak openen
calendar-open-todo = Taak openen
calendar-open-day = Dag openen
calendar-open-link = Openen
calendar-todo-new = Nieuwe taak
calendar-todo-add = Taak toevoegen
calendar-todo-day = Dag
calendar-todo-no-day = Geen dag
calendar-todo-time = Tijd
calendar-todo-priority = Prioriteit
calendar-todo-list = Lijst
calendar-todo-added = Taak toegevoegd
calendar-todo-changed = Taak gewijzigd
calendar-todo-kept = Taak niet gewijzigd
calendar-todo-moved = Taak verplaatst
calendar-todo-deleted = Taak verwijderd
calendar-todos-upcoming = Binnenkort
calendar-todos-all = Alle
calendar-todos-late = Te laat
calendar-todos-done = Gedaan
calendar-todos-none = Niets te doen
calendar-todos-none-why = Schrijf hierboven wat er is, met een dag als het er een heeft.
calendar-todos-none-today = Klaar voor vandaag
calendar-todos-none-today-why = Er is niets meer te doen. Geniet van de rest van de dag.
calendar-todos-none-sifted = Niets komt overeen
calendar-todos-none-sifted-why = Haal hierboven een filter weg om meer te zien.
calendar-todos-all-title = Alle taken
calendar-todos-show = In de agenda tonen
calendar-no-list = Er is geen lijst om aan toe te voegen
calendar-priority-none = Geen prioriteit
calendar-priority-high = Hoge prioriteit
calendar-priority-medium = Gemiddelde prioriteit
calendar-priority-low = Lage prioriteit
calendar-keys-chosen = Gekozen afspraak of taak
calendar-open = Openen
calendar-todo-check = Afvinken
calendar-todo-up = Taak omhoog
calendar-todo-down = Taak omlaag
calendar-todo-nest = Onderdeel maken van de taak erboven
calendar-todo-unnest = Uit de taak halen
calendar-arrange = Groeperen, sorteren en filteren
calendar-group = Groeperen
calendar-sort = Sorteren
calendar-sort-placed = Zoals in de lijst
calendar-sort-day = Op dag
calendar-sort-priority = Op prioriteit
calendar-sort-name = Op naam
calendar-todo-tag = Label
calendar-sift-none = Alles tonen
calendar-sift-drop = Niet meer filteren op { $filter }
calendar-group-nothing = Niet gegroepeerd
calendar-group-list = Op lijst
calendar-group-day = Op dag
calendar-group-priority = Op prioriteit
calendar-group-add = Taak toevoegen aan { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } taak
   *[other] { $count } taken
}
calendar-todos-week = Deze week
calendar-todos-later = Later
calendar-todo-parts = { $done } van { $all } onderdelen klaar
calendar-todo-set-day = Dag kiezen
calendar-todo-set-priority = Prioriteit kiezen
calendar-todo-set-list = Verplaatsen naar lijst
calendar-todo-choose-day = Dag kiezen…
calendar-next-week = Volgende week
calendar-todo-reopen = Heropenen
calendar-todo-fold = In- of uitklappen
calendar-todo-layout = Wisselen tussen lijst en bord
calendar-todos-as-list = Lijst
calendar-todos-as-board = Bord
calendar-todo-carry = Taak naar de volgende kolom verplaatsen
calendar-todo-literal = Als tekst laten staan
calendar-todo-parts-title = Onderdelen
calendar-todo-part-add = Onderdeel toevoegen

calendar-answer-accept = Accepteren
calendar-answer-decline = Weigeren
calendar-answered-accepted = Uitnodiging geaccepteerd
calendar-answered-tentative = Met misschien geantwoord
calendar-answered-declined = Uitnodiging geweigerd
calendar-invited-by = { $who } nodigt je uit
calendar-people-suggestions = Gevonden personen
calendar-people-remove = { $who } verwijderen
calendar-people-free = Iedereen is dan vrij
calendar-people-unknown = Het is niet bekend wanneer { $who } kan.
calendar-people-unread = ‘{ $text }’ is geen adres en is niet uitgenodigd
calendar-find-time = Tijd zoeken
calendar-find-time-none = Geen tijd in de komende twee weken past iedereen
calendar-find-time-failed = Kon geen tijd zoeken
calendar-repeat-choose = Aangepast…
calendar-repeat-every = Elke
calendar-repeat-unit = Eenheid
calendar-repeat-weekdays = Weekdagen
calendar-repeat-month-day = Dag van de maand
calendar-repeat-ends = Eindigt
calendar-repeat-never = Eindigt nooit
calendar-repeat-end-on = Tot en met
calendar-repeat-end-after = Aantal keren
calendar-repeat-count = Aantal keren
calendar-repeat-last-day = Laatste dag
calendar-repeat-day-number = op dag { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } kan dan niet.
       *[other] { $who } kunnen dan niet.
    }
calendar-unit-days =
    { $count ->
        [one] dag
       *[other] dagen
    }
calendar-unit-weeks =
    { $count ->
        [one] week
       *[other] weken
    }
calendar-unit-months =
    { $count ->
        [one] maand
       *[other] maanden
    }
calendar-unit-years =
    { $count ->
        [one] jaar
       *[other] jaar
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] op de eerste { $weekday }
        [second] op de tweede { $weekday }
        [third] op de derde { $weekday }
        [fourth] op de vierde { $weekday }
        [fifth] op de vijfde { $weekday }
       *[last] op de laatste { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] op de eerste { $weekday }
        [second] op de tweede { $weekday }
        [third] op de derde { $weekday }
        [fourth] op de vierde { $weekday }
        [fifth] op de vijfde { $weekday }
       *[last] op de laatste { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] op de eerste { $weekday }
        [second] op de tweede { $weekday }
        [third] op de derde { $weekday }
        [fourth] op de vierde { $weekday }
        [fifth] op de vijfde { $weekday }
       *[last] op de laatste { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Meer
calendar-keys-files = Bestanden en afdrukken
calendar-print = Afdrukken…
calendar-print-failed = Kon niet afdrukken
calendar-import = Importeren…
calendar-import-to = Aan welke agenda ‘{ $name }’ toevoegen?
calendar-file-failed = Kon ‘{ $name }’ niet openen
calendar-file-unknown = ‘{ $name }’ is geen agenda, persoon of e-mail
calendar-dropped = Wat je neerzette
calendar-received = De afspraak is bijgewerkt volgens het bericht
calendar-received-unknown = Het gaat over een afspraak die niet in je agenda’s staat
calendar-export = Exporteren…
calendar-export-which = Welke agenda exporteren?
calendar-export-failed = Kon ‘{ $name }’ niet opslaan
calendar-exported = ‘{ $name }’ opgeslagen
calendar-subscribe-to = Abonneren op { $address }?
calendar-subscribe = Abonneren
calendar-subscribed = Geabonneerd
calendar-find = Zoeken
calendar-find-what = Afspraken en taken
calendar-find-found = Gevonden
calendar-find-none = Niets gevonden
calendar-find-failed = Kon niet zoeken
calendar-imported =
    { $count ->
        [one] { $count } afspraak toegevoegd
       *[other] { $count } afspraken toegevoegd
    }
calendar-sidebar-width = Breedte van de zijbalk
calendar-pick-day = Dag
calendar-mail-failed = Mail antwoordt niet
