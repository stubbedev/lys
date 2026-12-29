### lys-mail-client

mail-title = Mail
mail-folders = Ordner
mail-messages = Nachrichten
mail-unified-inbox = Alle Posteingänge
mail-folder-inbox = Posteingang
mail-folder-drafts = Entwürfe
mail-folder-sent = Gesendet
mail-folder-archive = Archiv
mail-folder-junk = Spam
mail-folder-trash = Papierkorb
mail-account-offline = Offline
mail-account-syncing = Wird abgeglichen
mail-account-failed = Fehlgeschlagen
mail-account-sign-in = Anmeldung nötig
mail-unread-count = { $count ->
    [one] Eine ungelesen
   *[other] { $count } ungelesen
}
mail-thread-count = { $count ->
    [one] Eine Nachricht
   *[other] { $count } Nachrichten
}
mail-unread = Ungelesen
mail-has-attachments = Mit Anhängen
mail-flagged = Markiert
mail-unknown-sender = Unbekannter Absender
mail-no-subject = (kein Betreff)
mail-view-threaded = Nachrichten nach Unterhaltung gruppieren
mail-sync = Nach neuer Mail sehen
mail-sync-failed = Die Mail konnte nicht abgerufen werden
mail-loading = Wird geladen …
mail-folder-syncing = Wird abgeglichen …
mail-folder-syncing-detail = Die Nachrichten erscheinen hier, sobald der erste Abgleich des Kontos diesen Ordner erreicht.
mail-load-failed = Die Nachrichten konnten nicht geladen werden
mail-load-failed-detail = Prüfe, ob das Konto online ist, und versuche es erneut.
mail-unavailable = Mail läuft nicht
mail-unavailable-detail = Der Dienst lys-mail ist nicht erreichbar.
mail-no-accounts = Keine Mailkonten
mail-no-accounts-detail = Füge in den Einstellungen unter Konten ein Konto hinzu.
mail-empty-folder = Keine Nachrichten
mail-empty-folder-detail = Mails, die hier ankommen oder hierher verschoben werden, stehen in dieser Liste.
mail-empty-offline = { $account } ist offline, es kann also neuere Mails geben. Prüfe die Netzwerkverbindung und versuche es erneut.
mail-empty-failed = { $account } kann keine Mails abrufen, es kann also neuere geben. Den Grund nennt die Seitenleiste.
mail-empty-sign-in = { $account } bekommt erst nach der Anmeldung neue Mails. Melde dich in den Einstellungen unter Konten an.
mail-search-empty = Keine Nachrichten passen zu „{ $terms }“
mail-search-empty-detail = Versuche es mit weniger oder anderen Wörtern.
mail-no-message = Keine Nachricht ausgewählt
mail-message-failed = Die Nachricht konnte nicht gezeigt werden
mail-message-too-large = Die Nachricht ist zu groß, um angezeigt zu werden
mail-message-gone = Diese Nachricht existiert nicht mehr
mail-envelope-from = Von: { $who }
mail-envelope-to = An: { $who }
mail-envelope-date = Datum: { $when }
mail-envelope-subject = Betreff: { $subject }
mail-try-again = Erneut versuchen
mail-open-settings = Einstellungen öffnen
mail-settings-failed = Die Einstellungen konnten nicht geöffnet werden
mail-open-raw = Rohnachricht öffnen
mail-attachments = Anhänge
mail-attachment-open = { $name } öffnen ({ $size })
mail-attachment-look = Übersicht von { $name }
mail-attachment-failed = { $name } konnte nicht geöffnet werden

mail-action-failed = Die Aktion ist fehlgeschlagen
mail-undo-failed = Die Aktion konnte nicht rückgängig gemacht werden
mail-marked-read = { $count ->
    [one] Eine Nachricht als gelesen markiert
   *[other] { $count } Nachrichten als gelesen markiert
}
mail-marked-unread = { $count ->
    [one] Eine Nachricht als ungelesen markiert
   *[other] { $count } Nachrichten als ungelesen markiert
}
mail-flagged-done = { $count ->
    [one] Eine Nachricht markiert
   *[other] { $count } Nachrichten markiert
}
mail-unflagged-done = { $count ->
    [one] Markierung einer Nachricht entfernt
   *[other] Markierung von { $count } Nachrichten entfernt
}
mail-archived = { $count ->
    [one] Eine Nachricht archiviert
   *[other] { $count } Nachrichten archiviert
}
mail-trashed = { $count ->
    [one] Eine Nachricht in den Papierkorb verschoben
   *[other] { $count } Nachrichten in den Papierkorb verschoben
}
mail-moved = { $count ->
    [one] Eine Nachricht verschoben
   *[other] { $count } Nachrichten verschoben
}
mail-deleted = { $count ->
    [one] Eine Nachricht gelöscht
   *[other] { $count } Nachrichten gelöscht
}
mail-delete-title = { $count ->
    [one] Diese Nachricht endgültig löschen?
   *[other] { $count } Nachrichten endgültig löschen?
}
mail-delete-body = Sie werden vom Server entfernt und lassen sich nicht zurückholen.
mail-delete = Löschen
mail-move-title = In Ordner verschieben
mail-cancel = Abbrechen
mail-undo = Rückgängig
mail-search = Mail durchsuchen
mail-search-title = Suche: { $terms }
mail-filters-focus = Nachrichten filtern
mail-filters-clear = Filter zurücksetzen
mail-filter = Filter
mail-filter-all = Gelesen und ungelesen
mail-filter-any-time = Beliebige Zeit
mail-view-flat-on = Nachrichten einzeln
mail-show-message = Nachricht öffnen
mail-copy-address = Adresse kopieren
mail-write-to = Neue Nachricht an { $who }
mail-attachment-copy = { $name } kopieren
mail-copy-failed = Kopieren in die Zwischenablage fehlgeschlagen
mail-filter-unread = Ungelesen
mail-filter-read = Gelesen
mail-filter-flagged = Markiert
mail-filter-attachments = Mit Anhängen
mail-filter-today = Heute
mail-filter-week = Letzte 7 Tage
mail-filter-older = Älter
mail-filter-empty = Keine Nachrichten passen zu den Filtern
mail-filter-empty-detail = Schalte einen Filter aus, um mehr zu sehen.
mail-archive = Archivieren
mail-trash = In den Papierkorb
mail-toggle-read = Als gelesen oder ungelesen markieren
mail-toggle-flag = Markieren oder Markierung entfernen
mail-move = In Ordner verschieben …
mail-copy-link = Link kopieren
mail-link-copied = Link kopiert
mail-no-link = Diese Nachricht wurde ohne Kennung gesendet, daher kann nichts auf sie verweisen
mail-add-to-calendar = Zum Kalender hinzufügen …
mail-make-todo = Aufgabe erstellen …
mail-calendar-failed = Der Kalender konnte nicht geöffnet werden
mail-more = Weitere Aktionen
mail-picked = { $count ->
    [one] Eine ausgewählt
   *[other] { $count } ausgewählt
}
mail-mark-read = Als gelesen markieren
mail-mark-unread = Als ungelesen markieren
mail-flag = Markieren
mail-unflag = Markierung entfernen
mail-select-all = Alle Nachrichten auswählen
mail-select-also = Nachricht am Cursor hinzunehmen oder weglassen
mail-select-none = Nur eine Nachricht auswählen
mail-move-nowhere = Die Konten dieser Nachrichten haben keinen anderen Ordner gemeinsam

mail-compose-new = Neue Nachricht
mail-compose-title = Neue Nachricht
mail-compose-text = Nachrichtentext
mail-compose-send = Senden
mail-compose-send-tooltip = Nachricht senden
mail-compose-attach = Anhängen
mail-compose-attach-tooltip = Dateien anhängen
mail-compose-remove = { $name } entfernen
mail-compose-show-inline = { $name } im Text zeigen
mail-compose-cc-tooltip = Cc-Empfänger hinzufügen
mail-compose-bcc-tooltip = Bcc-Empfänger hinzufügen
mail-compose-suggestions = Adressen für { $field }
mail-compose-failed = Die Nachricht konnte nicht geöffnet werden
mail-compose-no-account = Fügen Sie in den Einstellungen ein E-Mail-Konto hinzu, um eine Nachricht zu schreiben
mail-compose-attach-failed = Die Datei konnte nicht angehängt werden
mail-compose-bad-address = Prüfen Sie die Adressen in { $field }
mail-compose-no-recipient = Fügen Sie einen Empfänger hinzu
mail-compose-send-failed = Die Nachricht konnte nicht gesendet werden
mail-compose-sent = Nachricht gesendet
mail-compose-sent-incomplete = Nachricht gesendet, aber nicht alles danach hat geklappt
mail-compose-save-failed = Der Entwurf konnte nicht gespeichert werden
mail-compose-saved = Entwurf gespeichert
mail-compose-saving = Wird gespeichert…
mail-compose-discard-title = Diese Nachricht verwerfen?
mail-compose-discard-body = Die Nachricht und ihr gespeicherter Entwurf werden gelöscht.
mail-compose-discard = Verwerfen
mail-compose-discard-tooltip = Nachricht und Entwurf löschen
mail-compose-close-tooltip = Entwurf speichern und schließen
mail-compose-too-large = Anhänge dürfen zusammen höchstens { $size } groß sein
mail-compose-forwarded = Weitergeleitete Nachricht
mail-compose-forward-attach = Stattdessen als Datei anhängen
mail-compose-forward-remove = Weitergeleitete Nachricht entfernen
mail-compose-forward-removed = Weitergeleitete Nachricht entfernt
mail-format = Formatierung
mail-format-bold = Fett
mail-format-italic = Kursiv
mail-format-underline = Unterstrichen
mail-format-link = Link
mail-format-heading = Überschrift
mail-format-bullets = Aufzählung
mail-format-numbered = Nummerierte Liste
mail-format-quote = Zitat
mail-format-picture = Bilder einfügen
mail-format-picture-attach = Bild stattdessen als Datei anhängen
mail-field-from = Von
mail-field-to = An
mail-field-cc = Kopie
mail-field-bcc = Blindkopie
mail-field-subject = Betreff
mail-field-date = Datum
mail-forward-header = -------- Weitergeleitete Nachricht --------
mail-reply-attribution = Am { $date } schrieb { $name }:
mail-reply = Antworten
mail-reply-all = Allen antworten
mail-forward = Weiterleiten

mail-delete-forever = Endgültig löschen
mail-view-toggle = Zwischen Unterhaltungen und Nachrichten wechseln
mail-sidebar-toggle = Seitenleiste ein- oder ausblenden
mail-sidebar-show = Seitenleiste anzeigen
mail-sidebar-hide = Seitenleiste ausblenden
mail-escape = Zurück zu einer Nachricht oder Seitenleiste schließen
mail-next-pane = Zum nächsten Bereich
mail-open-row = Unterhaltung oder Konto öffnen
mail-close-row = Unterhaltung oder Konto schließen
mail-page-down = Nachricht nach unten blättern
mail-page-up = Nachricht nach oben blättern
mail-accounts = Konten…
mail-shortcuts = Tastenkürzel
mail-keys-messages = Nachrichten
mail-keys-writing = Schreiben
mail-keys-navigation = Navigation
mail-account-fold = Ordner ausblenden
mail-account-unfold = Ordner anzeigen
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc: { $who }
mail-header-reading = Von { $who }, { $subject }, { $when }
mail-close = Schließen

