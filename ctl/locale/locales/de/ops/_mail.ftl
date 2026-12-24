### lysctl mail

mail-summary = Die E-Mails der Konten: lesen, ablegen und senden
mail-service = der E-Mail-Dienst
mail-client-service = das E-Mail-Programm
mail-param-account = Der Name, die Adresse oder die ID eines Kontos
mail-param-any-account = { mail-param-account }; ohne Angabe jedes Konto
mail-param-message = Die Nummer einer Nachricht, wie list und search sie zeigen
mail-param-messages = Die Nummern der Nachrichten, wie list und search sie zeigen
mail-param-unread = Nur ungelesene Nachrichten
mail-param-flagged = Nur markierte Nachrichten
mail-param-attachments = Nur Nachrichten mit Anhängen
mail-param-before = Nur Nachrichten, die älter als diese sind, um dort weiterzumachen, wo eine Liste endete
mail-param-limit = Wie viele Nachrichten höchstens aufgelistet werden, bis zu 500
mail-param-part = Der Teil eines Anhangs, wie show ihn ausgibt
mail-param-any-part = { mail-param-part }; ohne Angabe jeder Anhang
mail-param-address = Eine Adresse, schlicht oder wie in „Ann <ann@example.org>“
mail-param-attach = Eine anzuhängende Datei, beliebig oft
mail-param-text = Der Text der Nachricht
mail-param-html = Derselbe Inhalt als Webseite, für alle, die E-Mails so lesen; der reine Text wird trotzdem gebraucht
mail-param-subject = Der Betreff
mail-param-cc = Eine Adresse, die eine Kopie erhält, beliebig oft
mail-param-bcc = Eine Adresse, die eine Kopie erhält, ohne dass die anderen es sehen, beliebig oft
mail-param-from-identities = Die Absenderadresse; ohne Angabe die erste von identities
mail-param-from-original = Die Absenderadresse; ohne Angabe die, an die die Nachricht ging
mail-param-reply = Die Nachricht, auf die diese antwortet und deren Unterhaltung sie sich anschließt
mail-param-replaces = Der Entwurf, den diese Nachricht ersetzt; er wird samt Anhängen gelöscht
mail-param-all = Allen antworten, an die die Nachricht ging
mail-label-id = ID
mail-label-error = Fehler
mail-label-unread = Ungelesen
mail-label-role = Rolle
mail-label-message = Nachricht
mail-label-from = Von
mail-label-to = An
mail-label-cc = Kopie
mail-label-bcc = Blindkopie
mail-label-subject = Betreff
mail-label-part = Teil
mail-label-attachment = Anhang
mail-no-account = Es ist kein E-Mail-Konto eingerichtet.
mail-looking = sucht nach neuen E-Mails
mail-unread = ungelesen
mail-flagged = markiert
mail-attachments = Anhänge
mail-saved = gespeichert
mail-sent = gesendet
mail-opened = im E-Mail-Programm geöffnet
mail-error-no-account = kein Konto heißt { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } Konten heißen { $name }; nennen Sie eines davon über seine ID
}
mail-error-no-account-set-up = es ist kein E-Mail-Konto eingerichtet
mail-error-which-account = { $count ->
   *[other] es gibt { $count } Konten; nennen Sie das gemeinte
}
mail-error-no-folder = das Konto { $account } hat keinen Ordner namens { $name }
mail-error-find-message = Nachricht { $message } finden
mail-error-follow = { $name } verfolgen
mail-error-no-attachment = Nachricht { $message } hat keinen Anhang { $part }
mail-error-no-attachments = Nachricht { $message } hat keine Anhänge
mail-error-find-folder = den Zielordner finden
mail-error-save = einen Anhang speichern
mail-error-save-file = den Anhang { $file } speichern
mail-error-not-one-address = { $value } ist nicht genau eine Adresse
mail-error-html-without-text = eine Nachricht als Webseite braucht auch den reinen Text, für alle, die E-Mails so lesen
mail-error-no-identity = kein Konto sendet von { $address }

## accounts
mail-accounts = Die Konten auflisten und wie sie verbunden sind

## folders
mail-folders = Die Ordner auflisten und wie viele ungelesene Nachrichten jeder enthält
mail-folders-empty = Es gibt keine Ordner.

## identities
mail-identities = Die Adressen auflisten, von denen E-Mails gesendet werden
mail-identities-empty = Kein Konto sendet E-Mails.

## sync
mail-sync = Jetzt nach neuen E-Mails suchen
mail-sync-help = Es kehrt zurück, sobald die Konten mit der Suche begonnen haben, nicht erst, wenn die E-Mails da sind.

## sign-in
mail-sign-in = Die Anmeldung bei einem Konto im Browser beginnen
mail-sign-in-help = Es gibt die Adresse der Seite aus, auf der Sie sich anmelden. Das Konto verbindet sich, sobald das dort erledigt ist; accounts zeigt seinen Zustand.

## watch
mail-watch = Jede eintreffende Nachricht ausgeben
mail-watch-example-1 = für jede ein JSON-Objekt pro Zeile ausgeben

## watch-unread
mail-watch-unread = Ausgeben, wie viele ungelesene Nachrichten ein Ordner enthält, sobald sich das ändert
mail-watch-unread-help = folders gibt aus, wie viele jeder jetzt enthält.

## list
mail-list = Die neuesten Nachrichten der Posteingänge oder eines Ordners auflisten
mail-list-folder = Der Name eines Ordners oder seine Rolle, etwa archive oder sent
mail-list-empty = Es gibt keine Nachrichten.
mail-list-example-1 = die ungelesenen Nachrichten aller Posteingänge auflisten
mail-list-example-2 = die 50 neuesten Nachrichten im Archiv eines Kontos auflisten
mail-list-example-3 = die Nachrichten nach der auflisten, mit der eine Liste endete

## search
mail-search = Die Nachrichten mit bestimmten Wörtern auflisten, die neuesten zuerst
mail-search-help = Jedes Wort muss vollständig in der Nachricht vorkommen.
mail-search-words = Wonach gesucht wird
mail-search-empty = Keine Nachricht enthält das.

## thread
mail-thread = Die Nachrichten der Unterhaltung auflisten, zu der eine Nachricht gehört
mail-thread-help = Die ersten { $limit } werden aufgelistet.

## show
mail-show = Eine Nachricht ausgeben
mail-show-help = Sie wird als Text ausgegeben, auch wenn sie als Webseite gesendet wurde. Eine ungelesene Nachricht bleibt ungelesen.

## envelope
mail-envelope = Ausgeben, wer eine Nachricht an wen, wann und worüber gesendet hat

## display
mail-display = Eine Nachricht so ausgeben, wie das E-Mail-Programm sie zeigt, samt Kopfzeilen
mail-display-help = Skripte werden entfernt. Bilder aus dem Web werden weggelassen, sofern sie nicht angefordert werden, was dem Absender verrät, dass die Nachricht gelesen wurde.
mail-display-remote = Die Bilder aus dem Web laden

## raw
mail-raw = Eine Nachricht so ausgeben, wie sie gesendet wurde, samt Kopfzeilen
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = eine Nachricht als Datei aufbewahren

## attachment
mail-attachment = Den Inhalt eines Anhangs ausgeben
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = einen Anhang als Datei aufbewahren

## save
mail-save = Die Anhänge einer Nachricht als Dateien speichern
mail-save-help = Eine bereits vorhandene Datei bleibt erhalten, und der Anhang bekommt eine Nummer hinter seinem Namen.
mail-save-into = Der Zielordner; ohne Angabe der aktuelle
mail-save-empty = Es wurde nichts gespeichert.
mail-save-example-1 = alle Anhänge dort speichern
mail-save-example-2 = einen Anhang hier speichern

## mark
mail-mark = Nachrichten als gelesen, ungelesen, markiert oder nicht markiert kennzeichnen
mail-mark-mark = Wie sie gekennzeichnet werden
mail-mark-example-1 = zwei Nachrichten als gelesen kennzeichnen
mail-marked-read = { $count ->
    [one] { $count } Nachricht als gelesen gekennzeichnet
   *[other] { $count } Nachrichten als gelesen gekennzeichnet
}
mail-marked-unread = { $count ->
    [one] { $count } Nachricht als ungelesen gekennzeichnet
   *[other] { $count } Nachrichten als ungelesen gekennzeichnet
}
mail-marked-flagged = { $count ->
    [one] { $count } Nachricht markiert
   *[other] { $count } Nachrichten markiert
}
mail-marked-unflagged = { $count ->
    [one] Markierung von { $count } Nachricht entfernt
   *[other] Markierung von { $count } Nachrichten entfernt
}

## archive, trash, junk, move
mail-archive = Nachrichten ins Archiv verschieben
mail-trash = Nachrichten in den Papierkorb verschieben
mail-junk = Nachrichten in den Spam-Ordner verschieben
mail-move = Nachrichten in einen Ordner ihres Kontos verschieben
mail-move-folder = Der Name des Ordners, wie folders ihn zeigt
mail-move-example-1 = eine Nachricht zurück in den Posteingang holen
mail-moved = { $count ->
    [one] { $count } Nachricht { $folder ->
        [archive] ins Archiv
        [trash] in den Papierkorb
        [junk] in den Spam-Ordner
       *[other] nach { $folder }
    } verschoben
   *[other] { $count } Nachrichten { $folder ->
        [archive] ins Archiv
        [trash] in den Papierkorb
        [junk] in den Spam-Ordner
       *[other] nach { $folder }
    } verschoben
}

## delete
mail-delete = Nachrichten endgültig löschen, am Papierkorb vorbei
mail-delete-confirm = { $count ->
    [one] { $count } Nachricht endgültig löschen?
   *[other] { $count } Nachrichten endgültig löschen?
}
mail-deleted = { $count ->
    [one] { $count } Nachricht gelöscht
   *[other] { $count } Nachrichten gelöscht
}

## send
mail-send = Eine Nachricht senden
mail-send-help = Sie wird so gesendet, wie sie ist, ohne Fenster zum Durchsehen; compose öffnet eines.
mail-send-example-1 = eine Datei senden
mail-send-example-2 = den Inhalt einer Datei senden
mail-send-confirm = { $subject } an { $to } senden?

## send-reply
mail-send-reply = Eine Antwort auf eine Nachricht senden
mail-send-reply-help = Die Nachricht wird unter dem Text zitiert. Die Antwort wird so gesendet, wie sie ist, ohne Fenster zum Durchsehen; reply öffnet eines.
mail-send-reply-example-1 = allen antworten, an die die Nachricht ging
mail-send-reply-confirm = Eine Antwort auf Nachricht { $message } senden?
mail-send-reply-confirm-all = Allen eine Antwort senden, an die Nachricht { $message } ging?

## send-forward
mail-send-forward = Eine Nachricht samt Anhängen weiterleiten
mail-send-forward-help = Die Nachricht steht unter dem Text. Sie wird so gesendet, wie sie ist, ohne Fenster zum Durchsehen; forward öffnet eines.
mail-send-forward-example-1 = eine Nachricht weitergeben
mail-send-forward-confirm = Nachricht { $message } an { $to } weiterleiten?

## drafts
mail-drafts = Die Entwürfe auflisten, die neuesten zuerst
mail-drafts-empty = Es gibt keine Entwürfe.

## draft
mail-draft = Einen Entwurf ausgeben
mail-draft-help = open öffnet ihn im E-Mail-Programm, um daran weiterzuschreiben.
mail-draft-message = Die Nummer eines Entwurfs, wie drafts sie zeigt

## save-draft
mail-save-draft = Eine Nachricht als Entwurf aufbewahren, ohne sie zu senden
mail-save-draft-example-1 = eine Nachricht beginnen, um sie später fortzusetzen
mail-save-draft-example-2 = einen Entwurf neu schreiben

## compose
mail-compose = Eine neue Nachricht im E-Mail-Programm öffnen
mail-compose-text = Womit die Nachricht beginnt
mail-compose-example-1 = eine Nachricht mit einer Datei beginnen

## open
mail-open = Eine Nachricht im E-Mail-Programm öffnen
mail-open-help = Ein Entwurf öffnet sich zum Weiterschreiben.

## reply
mail-reply = Eine Antwort im E-Mail-Programm beginnen

## forward
mail-forward = Das Weiterleiten einer Nachricht im E-Mail-Programm beginnen
