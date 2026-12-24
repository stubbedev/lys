### lysctl notification

notification-summary = Die Benachrichtigungen und Nicht stören
notification-service = der Benachrichtigungsdienst
notification-param-id = Die ID einer Benachrichtigung, wie list sie zeigt
notification-param-summary = Ihr Titel, in einer Zeile
notification-param-body = Was unter dem Titel steht
notification-param-app = Der Name der App, von der sie kommt, statt des Programms, das sie sendet
notification-param-icon = Der Name eines Symbols oder der Pfad eines Bildes
notification-param-urgency = Wie wichtig sie ist
notification-label-arrived = Eingegangen
notification-label-summary = Titel
notification-label-body = Text
notification-label-actions = Aktionen
notification-label-notifications = Benachrichtigungen
notification-label-on-screen = Auf dem Bildschirm
notification-label-dnd = Nicht stören
notification-label-because = Weil
notification-label-until = Bis
notification-until = bis
notification-error-no-notification = es gibt keine Benachrichtigung { $id }
notification-error-until-state = eine Endzeit schaltet Nicht stören ein und passt zu keinem anderen Zustand als { $on }
notification-error-action = erwartet wird KEY=LABEL oder eine Beschriftung
notification-error-timeout = die Zeitspanne { $timeout } ist nicht länger als null
notification-error-no-action = es braucht eine Aktion, also eine Schaltfläche zum Drücken
notification-error-unanswered = niemand hat eine Schaltfläche der Benachrichtigung gedrückt

## list
notification-list = Die eingegangenen Benachrichtigungen auflisten, die neuesten zuerst
notification-list-help = Eine, die eine App als vorübergehend sendet, erscheint einmal und wird nicht behalten.
notification-list-limit = Wie viele Benachrichtigungen aufgelistet werden
notification-list-match = Nur die mit diesem Text in App, Titel oder Text auflisten, ohne Rücksicht auf Groß- und Kleinschreibung
notification-list-empty = Es gibt keine Benachrichtigungen.
notification-list-example-1 = die letzten fünf auflisten, die eine Rechnung erwähnen

## show
notification-show = Eine Benachrichtigung vollständig mit ihren Aktionen anzeigen

## status
notification-status = Anzeigen, wie viele Benachrichtigungen es gibt, und Nicht stören

## create
notification-create = Eine Benachrichtigung senden und ihre ID ausgeben
notification-create-help = Eine kritische bleibt, bis sie geschlossen wird, und kommt durch Nicht stören, sofern die Einstellungen sie nicht zurückhalten.
notification-create-timeout = Wie lange sie bleibt, statt so lange, wie die Einstellungen sagen
notification-create-example-1 = melden, dass eine Sicherung fertig ist
notification-create-example-2 = vor einer vollen Festplatte warnen

## ask
notification-ask = Eine Benachrichtigung mit Schaltflächen senden und den Schlüssel der gedrückten ausgeben
notification-ask-help = Wird die Benachrichtigung stattdessen geschlossen oder nicht rechtzeitig beantwortet, endet der Befehl mit Status { $status }. { $default } ist der Schlüssel eines Klicks auf die Benachrichtigung selbst.
notification-ask-timeout = Wie lange auf eine Antwort gewartet wird, statt bis eine kommt
notification-ask-action = Eine Schaltfläche, als KEY=LABEL oder nur als Beschriftung
notification-ask-example-1 = yes oder no ausgeben
notification-ask-example-2 = eine Minute auf einen Druck warten

## invoke
notification-invoke = Eine Aktion einer Benachrichtigung auslösen, wie ein Druck auf ihre Schaltfläche
notification-invoke-help = Die App, die sie gesendet hat, muss noch laufen. { $default } ist ein Klick auf die Benachrichtigung selbst.
notification-invoke-action = Der Schlüssel der Aktion, wie show ihn ausgibt
notification-invoke-example-1 = öffnen, worum es in Benachrichtigung 12 geht

## dismiss
notification-dismiss = Benachrichtigungen schließen und vergessen

## clear
notification-clear = Alle Benachrichtigungen schließen und vergessen
notification-clear-confirm = Alle Benachrichtigungen endgültig vergessen?

## dnd
notification-dnd = Nicht stören ausgeben, setzen oder umschalten
notification-dnd-help = Solange es eingeschaltet ist, werden Benachrichtigungen behalten, ohne angezeigt zu werden.
notification-dnd-state = Ob Sie in Ruhe gelassen werden wollen, statt es auszugeben
notification-dnd-until = Bis zu einer Uhrzeit wie 17:30 oder für eine Weile wie 1h einschalten
notification-dnd-example-1 = einschalten, oder ausschalten, wenn es an ist
notification-dnd-example-2 = bis halb sechs einschalten
notification-dnd-example-3 = für 45 Minuten einschalten

## watch
notification-watch = Ausgeben, was status jetzt zeigt und wann immer sich das ändert

## incoming
notification-incoming = Jede eingehende Benachrichtigung ausgeben
notification-incoming-help = Eine, die eine andere ersetzt, wird ebenfalls ausgegeben, unter derselben ID, aber keine, die eine App als vorübergehend sendet.
