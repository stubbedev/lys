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
       *[other] { $count } Kalender heißen { $name }; nennen Sie einen davon über seine ID
    }
calendar-error-no-event = kein Termin der nächsten { $days } Tage heißt { $name }
calendar-error-no-call = kein Termin der nächsten { $days } Tage hat einen Anruf
calendar-error-no-call-called = kein Termin der nächsten { $days } Tage mit einem Anruf heißt { $name }
calendar-error-not-time = { $value } ist keine Zeit wie 2026-03-04, today oder 2026-03-04T15:30
calendar-param-calendar = Der Name oder die ID eines Kalenders
calendar-label-from = Liegt in
calendar-error-no-usual = es gibt keinen Kalender für Neues; nennen Sie einen
calendar-error-one-place = ein Kalender liegt an einem Ort: Geben Sie einen Ordner, eine Adresse oder ein Konto an
calendar-param-times = Welche Male eines wiederkehrenden Termins: dieses, dieses und spätere oder alle

## list
calendar-list = Die Kalender auflisten
calendar-list-help = Ein Kalender liegt bei lys-calendar allein, in einem Ordner mit .ics-Dateien, unter einer Adresse im Web oder auf dem Server eines Kontos.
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

## search
calendar-search = Termine über die Wörter darin finden
calendar-search-help = Wörter werden über ihren Anfang gefunden. Von einem wiederkehrenden Termin wird das nächste Mal gezeigt.
calendar-search-words = Die gesuchten Wörter
calendar-search-empty = Kein Termin enthält diese Wörter.

## add
calendar-add = Einen Kalender hinzufügen
calendar-add-help = Ohne Ordner, Adresse oder Konto liegt der Kalender allein auf diesem Computer.
calendar-add-example-1 = einen Ordner mit .ics-Dateien zeigen und darin schreiben
calendar-add-example-2 = einen Kalender im Web zeigen
calendar-add-name = Wie der Kalender heißen soll
calendar-add-folder = Der Ordner mit .ics-Dateien, der gezeigt wird
calendar-add-url = Die Adresse im Web, von der der Kalender gelesen wird
calendar-add-account = Das Konto, auf dem der Kalender angelegt wird, über seine ID

## remove
calendar-remove = Einen Kalender entfernen
calendar-remove-help = Ein Kalender auf diesem Computer wird mit seinen Terminen gelöscht, einer eines Kontos auch auf dessen Server. Ein Ordner und eine Adresse bleiben, wie sie sind.
calendar-remove-confirm = Den Kalender { $name } entfernen?
calendar-remove-originals = Auch die Originale der Aufgaben löschen, die Ihnen in einem Dokument oder Chat zugewiesen wurden; sie lassen sich nicht zurückholen
calendar-remove-originals-confirm = Den Kalender { $name } entfernen und die Originale in Dokumenten und Chats von Aufgaben löschen, die Ihnen zugewiesen wurden? Diese lassen sich nicht zurückholen.
calendar-removed = Entfernt

## sync
calendar-sync = Die Kalender jetzt synchronisieren

## new
calendar-create = Einen Termin aus Worten hinzufügen
calendar-create-help = Ein Tag, eine Uhrzeit, ein Ort und die Wiederholung werden verstanden. Niemand wird eingeladen.
calendar-create-example = ein Mittagessen am Freitag hinzufügen
calendar-create-words = Was, wann und wo
calendar-create-calendar = Der Kalender, zu dem er kommt, der übliche, wenn nicht angegeben

## edit
calendar-edit = Einen Termin der nächsten { $days } Tage ändern
calendar-edit-help = Nur was angegeben ist, ändert sich. Die Wörter werden wie bei einem neuen Termin gelesen: Tag, Uhrzeit, Ort und Wiederholung ändern diese, und der Rest ist sein neuer Name. An einem anderen Tag behält er seine Uhrzeit, und er bleibt so lang, wie er war. Von einem wiederkehrenden Termin wird nur das nächste Mal geändert, wenn nichts anderes angegeben ist.
calendar-edit-example-1 = ein Mittagessen und die späteren auf Freitag um eins legen
calendar-edit-example-2 = einen Termin ohne Ort in einen anderen Kalender legen
calendar-edit-words = Was anders werden soll: ein neuer Name, ein Tag, eine Uhrzeit, ein Ort
calendar-edit-calendar = Der Kalender, in den er mit allen Malen kommt
calendar-edit-tell = Wem die Änderung gesagt wird; nicht niemandem, wo der Server des Kalenders die Gäste selbst benachrichtigt
calendar-error-one-time = die Wiederholung lässt sich nicht für ein einziges Mal ändern: geben Sie { $flag } later oder all an

## answer
calendar-answer = Eine Einladung beantworten
calendar-answer-help = Wer einlädt, erfährt es per E-Mail.
calendar-answer-reply = Was geantwortet wird
calendar-answer-comment = Was dem Einladenden gesagt wird

## delete
calendar-delete = Einen Termin der nächsten { $days } Tage löschen
calendar-delete-help = Von einem wiederkehrenden Termin wird nur das nächste Mal gelöscht, wenn nichts anderes angegeben ist.
calendar-delete-tell = Wem gesagt wird, dass der Termin ausfällt; nicht niemandem, wo der Server des Kalenders die Gäste selbst benachrichtigt
calendar-delete-confirm = { $name } löschen?

## problems
calendar-label-problem = Problem
calendar-label-reason = Grund
calendar-problems = Die Änderungen auflisten, die nicht durchgingen
calendar-problems-help = Ein Server kann eine Änderung ablehnen, und eine Nachricht an Gäste kann scheitern. Termine und Aufgaben werden beide aufgelistet.
calendar-problems-empty = Alle Änderungen gingen durch.
calendar-problem-refused = Der Server hat diese Änderung nicht angenommen.
calendar-problem-unsent = Die Nachricht dazu konnte nicht gesendet werden.
calendar-problem-copied = Dies wurde an zwei Stellen geändert, und beides ist erhalten.
calendar-problem-revived = Dies wurde anderswo gelöscht, nachdem es hier geändert wurde, und ist wieder da.
calendar-problem-restored = Dies wurde anderswo geändert, nachdem es hier gelöscht wurde, und ist wieder da.

## settle
calendar-settle = Eine Änderung klären, die nicht durchging
calendar-settle-help = Der Termin oder die Aufgabe ist wie auf dem Server, sobald die Änderung verworfen ist, und eine Nachricht wird nicht gesendet.
calendar-settle-problem = Der Name des Termins oder der Aufgabe oder die ID des Problems
calendar-settle-how = Was zu tun ist: erneut senden oder verwerfen
calendar-error-no-problem = keine Änderung an { $name } wartet auf Klärung
calendar-error-several-problems =
    { $count ->
       *[other] { $count } Änderungen an { $name } gingen nicht durch; nennen Sie eine mit ihrer ID
    }
calendar-error-no-retry = von { $name } gibt es nichts erneut zu senden; verwerfen Sie es
