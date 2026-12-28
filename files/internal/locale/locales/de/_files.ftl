### lys-files

files-title = Dateien
files-new-tab = Neuer Tab
files-open = Öffnen
files-open-in-new-tab = In neuem Tab öffnen
files-open-with = Öffnen mit
files-no-apps = Keine App öffnet diese Dateien
files-cut = Ausschneiden
files-copy = Kopieren
files-paste = Einfügen
files-rename = Umbenennen
files-trash = In den Papierkorb verschieben
files-delete = Endgültig löschen
files-new-folder = Neuer Ordner
files-new-file = Neue Datei
files-folder-name = Ordnername
files-file-name = Dateiname
files-create = Erstellen
files-terminal = Terminal hier öffnen
files-copy-path = Pfad kopieren
files-properties = Eigenschaften
files-selection = Auswahl
files-select-all = Alles auswählen
files-select-none = Nichts auswählen
files-restore = Wiederherstellen
files-empty-trash = Papierkorb leeren
files-undo = Rückgängig
files-cancel = Abbrechen
files-close = Schließen
files-close-running-title = { $count ->
    [one] Ein Vorgang läuft noch
   *[other] { $count } Vorgänge laufen noch
}
files-close-running-body = Wenn das Fenster geschlossen wird, wird abgebrochen, was noch nicht fertig ist.
files-keep-open = Geöffnet lassen
files-stop-and-close = Abbrechen und schließen
files-skip = Überspringen
files-keep-both = Beide behalten
files-replace = Ersetzen
files-conflict-title = { $name } liegt bereits in { $folder }
files-conflict-file = Die vorhandene Datei ersetzen, beide behalten oder diese überspringen?
files-conflict-folder = Den vorhandenen Ordner samt Inhalt ersetzen, beide behalten oder diesen überspringen?
files-conflict-all = Für jeden Konflikt so verfahren
files-delete-title = { $count ->
    [one] { $name } endgültig löschen?
   *[other] { $count } Elemente endgültig löschen?
}
files-delete-body = Dies kann nicht rückgängig gemacht werden.
files-delete-no-trash-body = Ein Netzwerkort hat keinen Papierkorb: Die Dateien werden endgültig gelöscht. Dies kann nicht rückgängig gemacht werden.
files-delete-confirm = Löschen
files-empty-title = Papierkorb leeren?
files-progress-copy = { $done } von { $of } werden kopiert
files-progress-move = { $done } von { $of } werden verschoben
files-progress-delete = { $done } von { $of } werden gelöscht
files-progress-trash = { $done } von { $of } werden in den Papierkorb verschoben
files-progress-empty = Papierkorb wird geleert: { $done } von { $of }
files-progress-undo = Wird rückgängig gemacht: { $done } von { $of }
files-progress-redo = Wird wiederholt: { $done } von { $of }
files-copy-failed = Nicht alle Dateien konnten kopiert werden
files-move-failed = Nicht alle Dateien konnten verschoben werden
files-delete-failed = Nicht alle Dateien konnten gelöscht werden
files-trash-failed = Nicht alle Dateien konnten in den Papierkorb verschoben werden
files-empty-failed = Der Papierkorb konnte nicht geleert werden
files-undo-failed = Die letzte Änderung konnte nicht rückgängig gemacht werden
files-redo-failed = Die Änderung konnte nicht wiederholt werden
files-extract-here = Hier entpacken
files-extract-to = Nach { $name }/ entpacken
files-compress = Komprimieren
files-progress-extract = { $name } wird entpackt
files-progress-compress = Wird in { $name } komprimiert
files-extract-failed = { $name } konnte nicht entpackt werden
files-extract-unsupported = { $name } hat ein Format, das nicht entpackt werden kann
files-extract-corrupt = { $name } ist beschädigt und wurde nicht entpackt
files-extract-unsafe = { $name } würde außerhalb seines Ordners schreiben und wurde nicht entpackt
files-extract-no-space = Zum Entpacken von { $name } ist nicht genug Platz frei
files-extract-bomb = { $name } entpackt sich zu weit mehr, als es enthält, und wurde nicht entpackt
files-compress-failed = { $name } konnte nicht erstellt werden
files-browse = Inhalt durchsuchen
files-progress-browse = { $name } wird geöffnet
files-extract = Entpacken
files-password = Passwort
files-password-title = { $name } ist verschlüsselt
files-password-wrong = Das Passwort für { $name } ist falsch
files-password-body = Geben Sie das Passwort ein, um es zu entpacken.
files-restore-failed = Nicht alle Dateien konnten wiederhergestellt werden
files-rename-failed = { $name } konnte nicht umbenannt werden
files-create-failed = { $name } konnte nicht erstellt werden
files-clipboard-failed = Die Zwischenablage konnte nicht verwendet werden
files-paste-empty = Es gibt keine Dateien zum Einfügen
files-nothing-to-undo = Es gibt nichts rückgängig zu machen
files-nothing-to-redo = Es gibt nichts zu wiederholen
files-missing = { $path } ist nicht vorhanden
files-open-failed = { $name } konnte nicht geöffnet werden
files-sent-back = { $name } wurde auf { $server } gespeichert
files-send-back-failed = { $name } konnte nicht auf { $server } gespeichert werden
files-conflict-remote-title = { $name } wurde auf { $server } geändert
files-conflict-remote-body = Die Datei wurde dort geändert, seit sie geöffnet wurde. Durch die hier gespeicherte Fassung ersetzen oder die auf dem Server behalten?
files-keep-server = Server-Fassung behalten
files-close-edits-title = { $count ->
    [one] Eine Datei von einem Netzwerkort ist noch geöffnet
   *[other] { $count } Dateien von Netzwerkorten sind noch geöffnet
}
files-close-edits-body = Sobald das Fenster geschlossen ist, bleiben Änderungen daran auf diesem Rechner und werden nicht zurückgesendet.
files-open-with-failed = { $count ->
    [one] { $app } konnte { $name } nicht öffnen
   *[other] { $app } konnte die { $count } Elemente nicht öffnen
}
files-terminal-failed = Es konnte kein Terminal geöffnet werden
files-properties-failed = Die Eigenschaften konnten nicht gelesen werden
files-trashed = { $count ->
    [one] { $name } wurde in den Papierkorb verschoben
   *[other] { $count } Elemente wurden in den Papierkorb verschoben
}
files-prop-title = { $count ->
    [one] { $name }
   *[other] { $count } Elemente
}
files-prop-name = Name
files-prop-type = Typ
files-prop-location = Ort
files-prop-size = Größe
files-prop-contents = { $size }, { $count ->
    [one] ein Element
   *[other] { $count } Elemente
}
files-prop-modified = Geändert
files-prop-permissions = Berechtigungen
files-status-items = { $count ->
    [0] Keine Elemente
    [one] Ein Element
   *[other] { $count } Elemente
}
files-status-selected = { $total ->
    [one] Ein Element ausgewählt
   *[other] { $count ->
        [one] Eines von { $total } Elementen ausgewählt
       *[other] { $count } von { $total } Elementen ausgewählt
    }
}
files-status-size = { $selection } ({ $size })
files-reopen-tab = Geschlossenen Tab wieder öffnen
files-close-tab = Tab schließen
