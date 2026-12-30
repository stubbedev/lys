notes-title = Notities
notes-text = Tekst van de notitie
notes-untitled = Naamloze notitie
notes-no-more-text = Geen verdere tekst

notes-places = Mappen en labels
notes-list = Notities
notes-all = Alle notities
notes-today = Vandaag
notes-pinned-list = Vastgezet
notes-folders = Mappen
notes-tags = Labels
notes-top-folder = Geen map
notes-found = Gevonden
notes-count =
    { $count ->
        [one] { $count } notitie
       *[other] { $count } notities
    }
notes-where = { $folder } · { $when }
notes-is-pinned = vastgezet

notes-new = Nieuwe notitie
notes-new-from-template = Nieuwe notitie van sjabloon
notes-make-template = Bewaren als sjabloon
notes-template-made = ‘{ $title }’ is nu een sjabloon
notes-small-window = Openen in een klein venster
notes-pin = Vastzetten of losmaken
notes-pinned = Notitie vastgezet
notes-unpinned = Notitie losgemaakt
notes-move = Naar map verplaatsen…
notes-moved = Verplaatst naar ‘{ $folder }’
notes-copy-link = Link kopiëren
notes-link-copied = Link gekopieerd
notes-link-not-copied = De link kon niet worden gekopieerd
notes-delete = Notitie verwijderen
notes-deleted = Notitie naar de prullenbak verplaatst
notes-undo = Ongedaan maken
notes-redo = Opnieuw
notes-undo-gone = Er is niets meer om ongedaan te maken
notes-undo-failed = De wijziging kon niet ongedaan worden gemaakt
notes-more-actions = Meer

notes-copy = Kopiëren
notes-copied = Notitie gekopieerd
notes-not-copied = De notitie kon niet worden gekopieerd
notes-copy-formatted = Kopiëren als opgemaakte tekst
notes-copy-markdown = Kopiëren als Markdown
notes-export = Exporteren
notes-exported = Geëxporteerd naar ‘{ $name }’
notes-exported-without = Geëxporteerd naar ‘{ $name }’ zonder { $pictures }
notes-export-taken = ‘{ $folder }’ heeft al andere afbeeldingen met deze namen
notes-export-failed = De notitie kon niet worden geëxporteerd
notes-export-pdf = PDF
notes-export-page = Webpagina
notes-export-markdown = Markdown

notes-versions = Geschiedenis
notes-versions-close = Geschiedenis sluiten
notes-versions-failed = De geschiedenis kon niet worden gelezen
notes-no-versions = Van deze notitie is nog niets bewaard
notes-version-now = Nu
notes-version-first = Eerste versie
notes-version-changed =
    { $count ->
        [0] Alleen leestekens gewijzigd
        [one] { $count } woord gewijzigd
       *[other] { $count } woorden gewijzigd
    }
notes-version-shown = Getoond: { $version }
notes-show-changes = Wijzigingen tonen
notes-restore = Terugzetten
notes-restored = Teruggezet zoals ze was: { $when }
notes-version-gone = Deze versie is er niet meer

notes-add-todo = Aan agenda toevoegen
notes-show-person = Tonen wie dit is
notes-offer-todo = Aan agenda toevoegen: { $when }
notes-todo-added = Aan je taken toegevoegd
notes-mention-days = Dagen
notes-mention-people = Personen
notes-mention-events = Afspraken
notes-mention-todos = Taken
notes-mention-notes = Notities
notes-remind-me = Herinner me: { $when }
notes-reminder-added = Je wordt herinnerd: { $when }
notes-todo-not-added = De taak kon niet aan de agenda worden toegevoegd

notes-use-page-title = Titel van de pagina gebruiken
notes-show-page-card = Als kaart met de titel van de pagina tonen
notes-linked-from = Gelinkt vanuit
notes-open-note = “{ $title }” openen

notes-search = Alle notities doorzoeken
notes-find-here = Zoeken in deze notitie
notes-find-next = Volgende resultaat
notes-find-previous = Vorige resultaat
notes-find-close = Zoeken sluiten
notes-find-match = { $match } van { $matches }
notes-find-none = Niet gevonden
notes-replace-with = Vervangen door
notes-replace = Vervangen
notes-replace-all = Alles vervangen
notes-replaced = { $count ->
    [one] { $count } vervangen
   *[other] { $count } vervangen
}

notes-new-folder = Nieuwe map
notes-new-folder-in = Nieuwe map in ‘{ $folder }’
notes-rename-folder = Naam van map wijzigen
notes-delete-folder = Map verwijderen
notes-create = Maken
notes-rename = Naam wijzigen
notes-folder-made = Map ‘{ $folder }’ gemaakt
notes-folder-renamed = Map heet nu ‘{ $folder }’
notes-folder-deleted = Map ‘{ $folder }’ naar de prullenbak verplaatst
notes-refused-name = Een map kan niet zo heten
notes-refused-hidden = Een naam die met een punt begint, zou de map verbergen
notes-refused-long = De naam is te lang
notes-refused-exists = Er is er al een met deze naam
notes-refused-itself = Een map kan niet in zichzelf
notes-refused-gone = De map is er niet meer
notes-refused-picture = In die map staat al een andere afbeelding met dezelfde naam

notes-none = Nog geen notities
notes-none-detail = Wat je schrijft, blijft hier bewaard als gewone Markdown-bestanden.
notes-none-today = Vandaag nog niets geschreven
notes-none-today-detail = Notities die je vandaag wijzigt, staan hier.
notes-none-pinned = Geen vastgezette notities
notes-none-pinned-detail = Zet een notitie vast met { $key } om die hier te vinden.
notes-none-tagged = Geen notities met dit label
notes-none-tagged-detail = Schrijf ergens in een notitie #label.
notes-none-in-folder = Deze map is leeg
notes-none-in-folder-detail = Sleep notities naar de map om ze hierheen te verplaatsen.
notes-nothing-found = Niets gevonden
notes-nothing-found-detail = Geen enkele notitie bevat al deze woorden.
notes-none-open = Er is geen notitie geopend
notes-none-open-detail = Kies er een, of druk op { $key } om te beginnen.

notes-not-saved = Nog niet bewaard; er wordt opnieuw geprobeerd
notes-gone = De notitie is weg; een wijziging brengt die terug
notes-gone-elsewhere = De notitie is er niet meer
notes-both-kept = Ook elders gewijzigd: beide blijven bewaard en dit is nu een eigen notitie
notes-picture-not-kept = De afbeelding kon niet bij de notitie worden bewaard
notes-no-page-title = De titel van de pagina kon niet worden gelezen
notes-link-refused = Zulke links worden niet vanuit een notitie geopend
notes-file-program = Het bestand is een programma en is niet geopend
notes-file-outside = Het bestand staat buiten de map met notities en is niet geopend
notes-file-gone = Het bestand is er niet meer
notes-file-failed = Het bestand kon niet worden geopend
notes-show-in-files = Tonen in Bestanden
notes-read-failed = De notities konden niet worden gelezen
notes-read-failed-detail = Ze staan veilig in hun map. Lees ze zo opnieuw.
notes-change-failed = De wijziging is niet gemaakt
notes-try-again = Opnieuw proberen
notes-cancel = Annuleren
notes-close = Sluiten

notes-icon = Pictogram…
notes-icon-add = Pictogram toevoegen
notes-icon-change = Pictogram wijzigen
notes-icon-search = Pictogrammen zoeken
notes-icon-emoji = Emoji
notes-icon-symbols = Pictogrammen
notes-icon-remove = Verwijderen
notes-icon-given = De notitie heeft een pictogram
notes-icon-removed = Het pictogram is weg
notes-write-here = Schrijf, of druk op / voor meer

notes-meeting-note = Vergadernotitie
notes-meeting = Vergadering
notes-meeting-people = Met:
notes-meeting-agenda = Agenda
notes-meeting-notes = Notities
notes-meeting-todos = Te doen

notes-settings = Instellingen…
notes-settings-failed = Instellingen kon niet worden geopend
notes-shortcuts = Sneltoetsen
notes-keys-notes = Notities
notes-keys-find = Zoeken
notes-keys-folders = Mappen
notes-keys-window = Venster
notes-sidebar-toggle = Zijbalk tonen of verbergen
notes-sidebar-show = Zijbalk tonen
notes-sidebar-hide = Zijbalk verbergen
notes-sidebar-close = Zijbalk sluiten
notes-sidebar-width = Breedte van de zijbalk
notes-alone-toggle = Alleen de notitie, of ook de lijst
notes-list-show = Lijst tonen
notes-list-hide = Alleen de notitie tonen
notes-list-width = Breedte van de lijst
notes-back = Terug naar de lijst
notes-next-pane = Volgend paneel
notes-read-again = Notities opnieuw lezen
