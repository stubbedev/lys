### lysctl calendar

calendar-summary = Die Termine der Kalender und ihre Anrufe
calendar-service = der Kalenderdienst
calendar-param-event = Der Name oder die UID eines Termins
calendar-label-calendar = Kalender
calendar-label-when = Wann
calendar-label-event = Termin
calendar-label-location = Ort
calendar-label-call = Anruf
calendar-label-link = Link
calendar-label-attendees = Teilnehmer
calendar-nothing = nichts in den nächsten { $days } Tagen
calendar-error-no-calendar = kein Kalender heißt { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } Kalender heißen { $name }; nennen Sie einen davon über seinen Ordner
    }
calendar-error-no-event = kein Termin der nächsten { $days } Tage heißt { $name }
calendar-error-no-call = kein Termin der nächsten { $days } Tage hat einen Anruf
calendar-error-no-call-called = kein Termin der nächsten { $days } Tage mit einem Anruf heißt { $name }
calendar-error-not-time = { $value } ist keine Zeit wie 2026-03-04, today oder 2026-03-04T15:30

## list
calendar-list = Die Kalender auflisten
calendar-list-help = Kalender sind Ordner mit .ics-Dateien, die vdirsyncer und andere füllen. Die Einstellungen der Uhr legen fest, welche der Desktop zeigt.
calendar-list-empty = Kein Kalender ist eingerichtet.

## events
calendar-events = Die Termine der nächsten Woche oder anderer Tage auflisten
calendar-events-help = Eine Zeit ist ein Tag wie 2026-03-04, today, tomorrow oder yesterday oder eine Minute wie 2026-03-04T15:30. Jedes Vorkommen eines wiederkehrenden Termins wird aufgelistet.
calendar-events-example-1 = die Termine von heute auflisten
calendar-events-example-2 = einen Monat eines Kalenders auflisten
calendar-events-from = Wann begonnen wird, jetzt, wenn nicht angegeben
calendar-events-until = Wann aufgehört wird, nach dem ganzen Tag, wenn es einer ist; eine Woche nach dem Beginn, wenn nicht angegeben
calendar-events-calendar = Der Name des einzigen aufzulistenden Kalenders
calendar-events-empty = Es gibt keine Termine.

## show
calendar-show = Einen Termin der nächsten { $days } Tage vollständig zeigen
calendar-show-help = Von einem wiederkehrenden Termin zeigt es den ersten, der nicht vorbei ist.

## next
calendar-next = Den Termin ausgeben, der als Nächstes beginnt
calendar-next-help = Ganztägige Termine werden ausgelassen.

## join
calendar-join = Den Anruf des laufenden oder nächsten Termins öffnen
calendar-join-help = Es findet die Links von Google Meet, Microsoft Teams, Zoom und Jitsi Meet in einem Termin.
calendar-join-event = Der Name oder die UID eines Termins mit Anruf

## watch
calendar-watch = Den Termin ausgeben, der als Nächstes beginnt, jetzt und wenn es ein anderer wird
