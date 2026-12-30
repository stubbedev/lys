notes-title = Notizen
notes-text = Text der Notiz
notes-untitled = Unbenannte Notiz
notes-no-more-text = Kein weiterer Text

notes-places = Ordner und Schlagwörter
notes-list = Notizen
notes-all = Alle Notizen
notes-today = Heute
notes-pinned-list = Angeheftet
notes-folders = Ordner
notes-tags = Schlagwörter
notes-top-folder = Kein Ordner
notes-found = Gefunden
notes-count =
    { $count ->
        [one] { $count } Notiz
       *[other] { $count } Notizen
    }
notes-where = { $folder } · { $when }
notes-is-pinned = angeheftet

notes-new = Neue Notiz
notes-new-from-template = Neue Notiz aus Vorlage
notes-make-template = Als Vorlage sichern
notes-template-made = „{ $title }“ ist jetzt eine Vorlage
notes-small-window = In kleinem Fenster öffnen
notes-pin = Anheften oder lösen
notes-pinned = Notiz angeheftet
notes-unpinned = Notiz gelöst
notes-move = In Ordner verschieben …
notes-moved = Nach „{ $folder }“ verschoben
notes-copy-link = Link kopieren
notes-link-copied = Link kopiert
notes-link-not-copied = Der Link ließ sich nicht kopieren
notes-delete = Notiz löschen
notes-deleted = Notiz in den Papierkorb gelegt
notes-undo = Rückgängig
notes-redo = Wiederholen
notes-undo-gone = Es gibt nichts mehr rückgängig zu machen
notes-undo-failed = Die Änderung ließ sich nicht rückgängig machen
notes-more-actions = Mehr

notes-copy = Kopieren
notes-copied = Notiz kopiert
notes-not-copied = Die Notiz ließ sich nicht kopieren
notes-copy-formatted = Als formatierten Text kopieren
notes-copy-markdown = Als Markdown kopieren
notes-export = Exportieren
notes-exported = Nach „{ $name }“ exportiert
notes-exported-without = „{ $name }“ ohne { $pictures } exportiert
notes-export-taken = In „{ $folder }“ sind schon andere Bilder dieser Namen
notes-export-failed = Die Notiz ließ sich nicht exportieren
notes-export-pdf = PDF
notes-export-page = Webseite
notes-export-markdown = Markdown

notes-versions = Verlauf
notes-versions-close = Verlauf schließen
notes-versions-failed = Der Verlauf ließ sich nicht lesen
notes-no-versions = Von dieser Notiz wurde noch nichts aufgehoben
notes-version-now = Jetzt
notes-version-first = Erste Fassung
notes-version-changed =
    { $count ->
        [0] Nur Satzzeichen geändert
        [one] { $count } Wort geändert
       *[other] { $count } Wörter geändert
    }
notes-version-shown = Gezeigt: { $version }
notes-show-changes = Änderungen zeigen
notes-restore = Wiederherstellen
notes-restored = Wiederhergestellt, wie sie war: { $when }
notes-version-gone = Diese Fassung ist nicht mehr da

notes-add-todo = In den Kalender aufnehmen
notes-show-person = Zeigen, wer das ist
notes-offer-todo = In den Kalender aufnehmen: { $when }
notes-todo-added = Zu deinen Aufgaben hinzugefügt
notes-mention-days = Tage
notes-mention-people = Personen
notes-mention-events = Termine
notes-mention-todos = Aufgaben
notes-mention-notes = Notizen
notes-remind-me = Erinnern: { $when }
notes-reminder-added = Du wirst erinnert: { $when }
notes-todo-not-added = Die Aufgabe ließ sich nicht in den Kalender aufnehmen

notes-use-page-title = Titel der Seite verwenden
notes-show-page-card = Als Karte mit dem Titel der Seite zeigen
notes-linked-from = Verlinkt in
notes-open-note = „{ $title }“ öffnen

notes-search = Alle Notizen durchsuchen
notes-find-here = In dieser Notiz suchen
notes-find-next = Nächster Treffer
notes-find-previous = Vorheriger Treffer
notes-find-close = Suche schließen
notes-find-match = { $match } von { $matches }
notes-find-none = Nicht gefunden
notes-replace-with = Ersetzen durch
notes-replace = Ersetzen
notes-replace-all = Alle ersetzen
notes-replaced = { $count ->
    [one] { $count } ersetzt
   *[other] { $count } ersetzt
}

notes-new-folder = Neuer Ordner
notes-new-folder-in = Neuer Ordner in „{ $folder }“
notes-rename-folder = Ordner umbenennen
notes-delete-folder = Ordner löschen
notes-create = Erstellen
notes-rename = Umbenennen
notes-folder-made = Ordner „{ $folder }“ erstellt
notes-folder-renamed = Ordner in „{ $folder }“ umbenannt
notes-folder-deleted = Ordner „{ $folder }“ in den Papierkorb gelegt
notes-refused-name = Ein Ordner kann nicht so heißen
notes-refused-hidden = Ein Name mit einem Punkt am Anfang würde den Ordner verbergen
notes-refused-long = Der Name ist zu lang
notes-refused-exists = Es gibt schon einen mit diesem Namen
notes-refused-itself = Ein Ordner kann nicht in sich selbst liegen
notes-refused-gone = Den Ordner gibt es nicht mehr
notes-refused-picture = In dem Ordner liegt schon ein anderes Bild mit diesem Namen

notes-none = Noch keine Notizen
notes-none-detail = Was du schreibst, wird hier in einfachen Markdown-Dateien aufbewahrt.
notes-none-today = Heute noch nichts geschrieben
notes-none-today-detail = Notizen, die du heute änderst, erscheinen hier.
notes-none-pinned = Keine angehefteten Notizen
notes-none-pinned-detail = Hefte eine Notiz mit { $key } an, um sie hier zu finden.
notes-none-tagged = Keine Notizen mit diesem Schlagwort
notes-none-tagged-detail = Schreibe #schlagwort irgendwo in eine Notiz, um sie zu verschlagworten.
notes-none-in-folder = Dieser Ordner ist leer
notes-none-in-folder-detail = Ziehe Notizen auf den Ordner, um sie hierher zu verschieben.
notes-nothing-found = Nichts gefunden
notes-nothing-found-detail = Keine Notiz enthält alle diese Wörter.
notes-none-open = Keine Notiz geöffnet
notes-none-open-detail = Wähle eine aus oder beginne mit { $key } eine neue.

notes-not-saved = Noch nicht gesichert; es wird erneut versucht
notes-gone = Die Notiz ist weg; eine Änderung bringt sie zurück
notes-gone-elsewhere = Die Notiz gibt es nicht mehr
notes-both-kept = Auch anderswo geändert: beide bleiben erhalten, und dies ist jetzt eine eigene Notiz
notes-picture-not-kept = Das Bild ließ sich nicht bei der Notiz ablegen
notes-no-page-title = Der Titel der Seite ließ sich nicht lesen
notes-link-refused = Solche Links werden aus einer Notiz nicht geöffnet
notes-file-program = Die Datei ist ein Programm und wurde nicht geöffnet
notes-file-outside = Die Datei liegt außerhalb des Notizordners und wurde nicht geöffnet
notes-file-gone = Die Datei ist nicht mehr da
notes-file-failed = Die Datei ließ sich nicht öffnen
notes-show-in-files = In Dateien anzeigen
notes-read-failed = Die Notizen ließen sich nicht lesen
notes-read-failed-detail = Sie liegen sicher in ihrem Ordner. Lies sie gleich noch einmal ein.
notes-change-failed = Die Änderung wurde nicht ausgeführt
notes-try-again = Erneut versuchen
notes-cancel = Abbrechen
notes-close = Schließen

notes-icon = Symbol…
notes-icon-add = Symbol hinzufügen
notes-icon-change = Symbol ändern
notes-icon-search = Symbole suchen
notes-icon-emoji = Emoji
notes-icon-symbols = Symbole
notes-icon-remove = Entfernen
notes-icon-given = Die Notiz hat ein Symbol
notes-icon-removed = Das Symbol ist entfernt
notes-write-here = Schreiben, oder / für mehr

notes-meeting-note = Besprechungsnotiz
notes-meeting = Besprechung
notes-meeting-people = Mit:
notes-meeting-agenda = Tagesordnung
notes-meeting-notes = Notizen
notes-meeting-todos = Aufgaben

notes-settings = Einstellungen…
notes-settings-failed = Die Einstellungen konnten nicht geöffnet werden
notes-shortcuts = Tastenkürzel
notes-keys-notes = Notizen
notes-keys-find = Suchen
notes-keys-folders = Ordner
notes-keys-window = Fenster
notes-sidebar-toggle = Seitenleiste ein- oder ausblenden
notes-sidebar-show = Seitenleiste einblenden
notes-sidebar-hide = Seitenleiste ausblenden
notes-sidebar-close = Seitenleiste schließen
notes-sidebar-width = Breite der Seitenleiste
notes-alone-toggle = Nur die Notiz oder auch die Liste
notes-list-show = Liste einblenden
notes-list-hide = Nur die Notiz zeigen
notes-list-width = Breite der Liste
notes-back = Zurück zur Liste
notes-next-pane = Nächster Bereich
notes-read-again = Notizen neu einlesen
