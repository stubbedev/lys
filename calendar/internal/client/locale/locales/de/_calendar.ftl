calendar-date = { $day }. { $month } { $year }
calendar-long-date = { $weekday }, { $day }. { $month } { $year }
calendar-month = { $month } { $year }
calendar-months = { $from } – { $to } { $year }
calendar-months-years = { $from } { $from-year } – { $to } { $year }
calendar-week-number = KW { $number }

calendar-view-choose = Ansicht
calendar-view-day = Tag
calendar-view-work-week = Arbeitswoche
calendar-view-week = Woche
calendar-view-month = Monat
calendar-view-year = Jahr
calendar-view-agenda = Agenda
calendar-view-todos = Aufgaben

calendar-view-show-all = Alle ganztägigen Termine zeigen
calendar-view-show-fewer = Weniger ganztägige Termine zeigen
calendar-all-day = Ganztägig
calendar-today = Heute
calendar-tomorrow = Morgen
calendar-yesterday = Gestern
calendar-busy = Beschäftigt
calendar-untitled = Ohne Titel
calendar-view-tentative = vorläufig
calendar-view-declined = abgelehnt
calendar-view-busy = beschäftigt
calendar-view-no-events = Keine Termine
calendar-view-more = { $shown } weitere
calendar-view-events =
    { $count ->
        [one] { $shown } Termin
       *[other] { $shown } Termine
    }
calendar-new-event = Neuer Termin
calendar-previous-month = Voriger Monat
calendar-next-month = Nächster Monat

calendar-previous = Zurück
calendar-previous-days = Vorige 3 Tage
calendar-next = Vor
calendar-next-days = Nächste 3 Tage
calendar-go-to-date = Gehe zu Datum
calendar-next-pane = Nächster Bereich
calendar-sidebar-toggle = Seitenleiste ein- oder ausblenden
calendar-sidebar-show = Seitenleiste einblenden
calendar-sidebar-hide = Seitenleiste ausblenden
calendar-sidebar-close = Seitenleiste schließen
calendar-sync = Jetzt abgleichen
calendar-undo = Rückgängig
calendar-redo = Wiederholen
calendar-declined-toggle = Abgelehnte Termine ein- oder ausblenden
calendar-accounts = Konten…
calendar-settings = Einstellungen…
calendar-settings-failed = Die Einstellungen konnten nicht geöffnet werden
calendar-shortcuts = Tastenkürzel
calendar-keys-views = Ansichten
calendar-keys-days = Tage
calendar-keys-changes = Änderungen
calendar-keys-window = Fenster

calendar-calendars = Kalender
calendar-kind-local = Auf diesem Computer
calendar-kind-folder = Ordner
calendar-kind-subscription = Abonnements
calendar-kind-online = Online
calendar-kind-contacts = Kontakte
calendar-state-offline = Offline
calendar-state-syncing = Wird abgeglichen
calendar-state-sign-in = Anmeldung nötig

calendar-unavailable = Keine Kalender zum Anzeigen
calendar-unavailable-why = Der Kalenderdienst hat nicht geantwortet.
calendar-try-again = Erneut versuchen
calendar-cancel = Abbrechen
calendar-close = Schließen
calendar-read-failed = Einige Tage konnten nicht gelesen werden.
calendar-offline = Offline. Änderungen werden gesendet, sobald eine Verbindung besteht.
calendar-offline-waiting =
    { $count ->
        [one] Offline. { $count } Änderung wird gesendet, sobald eine Verbindung besteht.
       *[other] Offline. { $count } Änderungen werden gesendet, sobald eine Verbindung besteht.
    }
calendar-problems =
    { $count ->
        [one] 1 Änderung braucht Ihre Aufmerksamkeit
       *[other] { $count } Änderungen brauchen Ihre Aufmerksamkeit
    }
calendar-problems-show = Zeigen
calendar-problem-refused = Der Server hat diese Änderung nicht angenommen.
calendar-problem-not-deleted = Der Server hat dies nicht gelöscht.
calendar-problem-unsent = Die Nachricht dazu konnte nicht gesendet werden.
calendar-problem-copied = Dies wurde an zwei Stellen geändert. Sie haben jetzt beides.
calendar-problem-revived = Dies wurde anderswo gelöscht, nachdem Sie es geändert hatten. Es ist wieder da.
calendar-problem-restored = Dies wurde anderswo geändert, nachdem Sie es gelöscht hatten. Es ist wieder da.
calendar-problem-drop = Meine Änderung rückgängig machen
calendar-problem-do-not-send = Nicht senden
calendar-problem-seen = OK
calendar-problem-dropped = Ihre Änderung wurde rückgängig gemacht
calendar-sync-failed = Die Kalender konnten nicht abgeglichen werden
calendar-change-failed = Die Änderung konnte nicht gespeichert werden
calendar-undo-changed = Es wurde seitdem geändert und lässt sich nicht rückgängig machen
calendar-undo-failed = Die Änderung konnte nicht rückgängig gemacht werden
calendar-todo-done = Aufgabe abgehakt
calendar-todo-reopened = Aufgabe wieder geöffnet

calendar-short-date = { $weekday }, { $day }. { $month }
calendar-short-date-year = { $weekday }, { $day }. { $month } { $year }

calendar-event = Termin
calendar-event-title = Titel
calendar-event-when = Wann
calendar-event-where = Wo
calendar-event-calendar = Kalender
calendar-event-people = Personen
calendar-event-call = Anruf
calendar-event-note = Notiz
calendar-event-reminder = Erinnerung
calendar-event-repeat = Wiederholung
calendar-event-link = Link
calendar-event-busy = Als beschäftigt anzeigen
calendar-event-private = Privat
calendar-event-more = Mehr…
calendar-starts-on = Beginnt am
calendar-starts-at = Beginnt um
calendar-ends-on = Endet am
calendar-ends-at = Endet um
calendar-join = Beitreten
calendar-add = Hinzufügen
calendar-save = Speichern
calendar-delete = Löschen
calendar-organizer = Organisiert
calendar-answer-accepted = Nimmt teil
calendar-answer-declined = Nimmt nicht teil
calendar-answer-tentative = Vielleicht
calendar-answer-none = Noch keine Antwort

calendar-repeat-none = Wiederholt sich nicht
calendar-repeat-workdays = Jeden Werktag
calendar-repeat-custom = Eigene Wiederholung
calendar-repeat-days =
    { $count ->
        [one] Jeden Tag
       *[other] Alle { $count } Tage
    }
calendar-repeat-weeks =
    { $count ->
        [one] Jede Woche
       *[other] Alle { $count } Wochen
    }
calendar-repeat-months =
    { $count ->
        [one] Jeden Monat
       *[other] Alle { $count } Monate
    }
calendar-repeat-years =
    { $count ->
        [one] Jedes Jahr
       *[other] Alle { $count } Jahre
    }
calendar-repeat-on = { $every } am { $days }
calendar-repeat-until = { $every } bis { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } Mal
       *[other] { $every }, { $count } Mal
    }

calendar-remind-none = Keine Erinnerung
calendar-remind-start = Zu Beginn
calendar-remind-custom = Zu einer eigenen Zeit
calendar-remind-minutes =
    { $count ->
        [one] { $count } Minute vorher
       *[other] { $count } Minuten vorher
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } Stunde vorher
       *[other] { $count } Stunden vorher
    }
calendar-remind-days =
    { $count ->
        [one] { $count } Tag vorher
       *[other] { $count } Tage vorher
    }
calendar-remind-day =
    { $count ->
        [0] Am Tag um { $time }
        [one] Am Tag davor um { $time }
       *[other] { $count } Tage vorher um { $time }
    }

calendar-ask-save = Änderungen speichern?
calendar-ask-change = Welche davon ändern?
calendar-ask-remove = Termin löschen?
calendar-ask-delete = Welche davon löschen?
calendar-ask-delete-originals = Auch das Original löschen?
calendar-delete-originals-note = { $count ->
    [one] Diese Aufgabe wurde Ihnen in einem Dokument oder Chat zugewiesen. Beim Löschen verschwindet dort auch das Original, das sich nicht zurückholen lässt.
   *[other] { $count } dieser Aufgaben wurden Ihnen in einem Dokument oder Chat zugewiesen. Beim Löschen verschwinden dort auch die Originale, die sich nicht zurückholen lassen.
}
calendar-delete-originals = Auch dort löschen
calendar-ask-move-originals = Verschieben und das Original löschen?
calendar-move-originals-note = { $count ->
    [one] Diese Aufgabe wurde Ihnen in einem Dokument oder Chat zugewiesen. Beim Verschieben in eine andere Liste wird dort das Original gelöscht, das sich nicht zurückholen lässt.
   *[other] { $count } dieser Aufgaben wurden Ihnen in einem Dokument oder Chat zugewiesen. Beim Verschieben in eine andere Liste werden dort die Originale gelöscht, die sich nicht zurückholen lassen.
}
calendar-move-originals = Verschieben und dort löschen
calendar-scope-this = Nur diesen
calendar-scope-later = Diesen und spätere
calendar-scope-all = Alle
calendar-tell-guests = Den Gästen mitteilen
calendar-server-tells-guests = Der Server des Kalenders benachrichtigt die Gäste selbst.
calendar-server-tells-organizer = Der Server des Kalenders teilt dem Organisator mit, dass Sie nicht kommen.

calendar-no-calendar = Es gibt keinen Kalender zum Hinzufügen
calendar-read-only = Dieser Kalender lässt sich nicht ändern
calendar-read-event-failed = Der Termin konnte nicht gelesen werden
calendar-read-todo-failed = Die Aufgabe konnte nicht gelesen werden
calendar-event-gone = Den Termin gibt es nicht mehr
calendar-todo-gone = Die Aufgabe gibt es nicht mehr
calendar-event-added = Termin hinzugefügt
calendar-event-changed = Termin geändert
calendar-event-moved = Termin verschoben
calendar-event-deleted = Termin gelöscht
calendar-event-kept = Termin nicht geändert
calendar-event-edit = Bearbeiten

calendar-todo = Aufgabe
calendar-open-message = Nachricht öffnen
calendar-open-note = Notiz öffnen
calendar-open-contact = Kontakt öffnen
calendar-open-event = Termin öffnen
calendar-open-todo = Aufgabe öffnen
calendar-open-day = Tag öffnen
calendar-open-link = Öffnen
calendar-todo-new = Neue Aufgabe
calendar-todo-add = Aufgabe hinzufügen
calendar-todo-day = Tag
calendar-todo-no-day = Kein Tag
calendar-todo-time = Uhrzeit
calendar-todo-priority = Priorität
calendar-todo-list = Liste
calendar-todo-added = Aufgabe hinzugefügt
calendar-todo-changed = Aufgabe geändert
calendar-todo-kept = Aufgabe nicht geändert
calendar-todo-moved = Aufgabe verschoben
calendar-todo-deleted = Aufgabe gelöscht
calendar-todos-upcoming = Demnächst
calendar-todos-all = Alle
calendar-todos-late = Überfällig
calendar-todos-done = Erledigt
calendar-todos-none = Nichts zu tun
calendar-todos-none-why = Schreibe oben, was ansteht, mit einem Tag, wenn es einen hat.
calendar-todos-none-today = Für heute alles erledigt
calendar-todos-none-today-why = Es ist nichts mehr offen. Einen schönen Tag noch.
calendar-todos-none-sifted = Nichts passt
calendar-todos-none-sifted-why = Entferne oben einen Filter, um mehr zu sehen.
calendar-todos-all-title = Alle Aufgaben
calendar-todos-show = Im Kalender zeigen
calendar-no-list = Es gibt keine Liste zum Hinzufügen
calendar-priority-none = Keine Priorität
calendar-priority-high = Hohe Priorität
calendar-priority-medium = Mittlere Priorität
calendar-priority-low = Niedrige Priorität
calendar-keys-chosen = Gewählter Termin oder Aufgabe
calendar-open = Öffnen
calendar-todo-check = Abhaken
calendar-todo-up = Aufgabe nach oben
calendar-todo-down = Aufgabe nach unten
calendar-todo-nest = Der Aufgabe darüber unterordnen
calendar-todo-unnest = Aus der Aufgabe herausnehmen
calendar-arrange = Gruppieren, sortieren und filtern
calendar-group = Gruppieren
calendar-sort = Sortieren
calendar-sort-placed = Wie in der Liste
calendar-sort-day = Nach Tag
calendar-sort-priority = Nach Priorität
calendar-sort-name = Nach Name
calendar-todo-tag = Schlagwort
calendar-sift-none = Alle anzeigen
calendar-sift-drop = Nicht mehr nach { $filter } filtern
calendar-group-nothing = Nicht gruppiert
calendar-group-list = Nach Liste
calendar-group-day = Nach Tag
calendar-group-priority = Nach Priorität
calendar-group-add = Aufgabe zu { $group } hinzufügen
calendar-group-said = { $group }, { $count ->
    [one] { $count } Aufgabe
   *[other] { $count } Aufgaben
}
calendar-todos-week = Diese Woche
calendar-todos-later = Später
calendar-todo-parts = { $done } von { $all } Teilen erledigt
calendar-todo-set-day = Tag festlegen
calendar-todo-set-priority = Priorität festlegen
calendar-todo-set-list = In Liste verschieben
calendar-todo-choose-day = Tag auswählen…
calendar-next-week = Nächste Woche
calendar-todo-reopen = Wieder öffnen
calendar-todo-fold = Ein- oder ausklappen
calendar-todo-layout = Zwischen Liste und Board wechseln
calendar-todos-as-list = Liste
calendar-todos-as-board = Board
calendar-todo-carry = Aufgabe in die nächste Spalte verschieben
calendar-todo-literal = Als Text belassen
calendar-todo-parts-title = Teile
calendar-todo-part-add = Teil hinzufügen

calendar-answer-accept = Annehmen
calendar-answer-decline = Ablehnen
calendar-answered-accepted = Einladung angenommen
calendar-answered-tentative = Mit Vielleicht geantwortet
calendar-answered-declined = Einladung abgelehnt
calendar-invited-by = { $who } lädt Sie ein
calendar-people-suggestions = Gefundene Personen
calendar-people-remove = { $who } entfernen
calendar-people-free = Alle haben dann Zeit
calendar-people-unknown = Wann { $who } Zeit hat, ist nicht bekannt.
calendar-people-unread = „{ $text }“ ist keine Adresse und wurde nicht eingeladen
calendar-find-time = Zeit finden
calendar-find-time-none = In den nächsten zwei Wochen passt keine Zeit allen
calendar-find-time-failed = Es konnte keine Zeit gefunden werden
calendar-repeat-choose = Benutzerdefiniert …
calendar-repeat-every = Alle
calendar-repeat-unit = Einheit
calendar-repeat-weekdays = Wochentage
calendar-repeat-month-day = Tag des Monats
calendar-repeat-ends = Endet
calendar-repeat-never = Endet nie
calendar-repeat-end-on = Bis
calendar-repeat-end-after = Anzahl
calendar-repeat-count = Anzahl der Termine
calendar-repeat-last-day = Letzter Tag
calendar-repeat-day-number = am { $day }.
calendar-people-busy =
    { $count ->
        [one] { $who } hat dann keine Zeit.
       *[other] { $who } haben dann keine Zeit.
    }
calendar-unit-days =
    { $count ->
        [one] Tag
       *[other] Tage
    }
calendar-unit-weeks =
    { $count ->
        [one] Woche
       *[other] Wochen
    }
calendar-unit-months =
    { $count ->
        [one] Monat
       *[other] Monate
    }
calendar-unit-years =
    { $count ->
        [one] Jahr
       *[other] Jahre
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] am ersten { $weekday }
        [second] am zweiten { $weekday }
        [third] am dritten { $weekday }
        [fourth] am vierten { $weekday }
        [fifth] am fünften { $weekday }
       *[last] am letzten { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] am ersten { $weekday }
        [second] am zweiten { $weekday }
        [third] am dritten { $weekday }
        [fourth] am vierten { $weekday }
        [fifth] am fünften { $weekday }
       *[last] am letzten { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] am ersten { $weekday }
        [second] am zweiten { $weekday }
        [third] am dritten { $weekday }
        [fourth] am vierten { $weekday }
        [fifth] am fünften { $weekday }
       *[last] am letzten { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Mehr
calendar-keys-files = Dateien und Drucken
calendar-print = Drucken …
calendar-print-failed = Drucken fehlgeschlagen
calendar-import = Importieren …
calendar-import-to = In welchen Kalender soll „{ $name }“?
calendar-file-failed = „{ $name }“ konnte nicht geöffnet werden
calendar-file-unknown = „{ $name }“ ist weder Kalender noch Person noch E-Mail
calendar-dropped = Das Abgelegte
calendar-received = Der Termin entspricht jetzt der Nachricht
calendar-received-unknown = Der Termin steht in keinem Ihrer Kalender
calendar-export = Exportieren …
calendar-export-which = Welchen Kalender exportieren?
calendar-export-failed = „{ $name }“ konnte nicht gespeichert werden
calendar-exported = „{ $name }“ gespeichert
calendar-subscribe-to = { $address } abonnieren?
calendar-subscribe = Abonnieren
calendar-subscribed = Abonniert
calendar-find = Suchen
calendar-find-what = Termine und Aufgaben
calendar-find-found = Gefunden
calendar-find-none = Nichts gefunden
calendar-find-failed = Suche fehlgeschlagen
calendar-imported =
    { $count ->
        [one] { $count } Termin hinzugefügt
       *[other] { $count } Termine hinzugefügt
    }
calendar-sidebar-width = Breite der Seitenleiste
calendar-pick-day = Tag
calendar-mail-failed = Mail antwortet nicht
