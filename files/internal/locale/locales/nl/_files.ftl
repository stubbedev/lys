### lys-files

files-title = Bestanden
files-new-tab = Nieuw tabblad
files-open = Openen
files-open-in-new-tab = Openen in nieuw tabblad
files-open-with = Openen met
files-no-apps = Geen app opent deze bestanden
files-cut = Knippen
files-copy = Kopiëren
files-paste = Plakken
files-rename = Hernoemen
files-trash = Naar de prullenbak verplaatsen
files-delete = Definitief verwijderen
files-new-folder = Nieuwe map
files-new-file = Nieuw bestand
files-folder-name = Mapnaam
files-file-name = Bestandsnaam
files-create = Aanmaken
files-terminal = Terminal hier openen
files-copy-path = Pad kopiëren
files-properties = Eigenschappen
files-selection = Selectie
files-select-all = Alles selecteren
files-select-none = Niets selecteren
files-restore = Terugzetten
files-empty-trash = Prullenbak legen
files-undo = Ongedaan maken
files-cancel = Annuleren
files-close = Sluiten
files-close-running-title = { $count ->
    [one] Er loopt nog een bewerking
   *[other] Er lopen nog { $count } bewerkingen
}
files-close-running-body = Als je het venster sluit, wordt afgebroken wat nog niet klaar is.
files-keep-open = Open laten
files-stop-and-close = Annuleren en sluiten
files-skip = Overslaan
files-keep-both = Beide houden
files-replace = Vervangen
files-conflict-title = { $name } staat al in { $folder }
files-conflict-file = Het bestaande bestand vervangen, beide houden of dit overslaan?
files-conflict-folder = De bestaande map met alles erin vervangen, beide houden of deze overslaan?
files-conflict-all = Dit voor elk conflict doen
files-delete-title = { $count ->
    [one] { $name } definitief verwijderen?
   *[other] { $count } items definitief verwijderen?
}
files-delete-body = Dit kan niet ongedaan worden gemaakt.
files-delete-no-trash-body = Een netwerklocatie heeft geen prullenbak: de bestanden worden definitief verwijderd. Dit kan niet ongedaan worden gemaakt.
files-delete-confirm = Verwijderen
files-empty-title = De prullenbak legen?
files-progress-copy = { $done } van { $of } kopiëren
files-progress-move = { $done } van { $of } verplaatsen
files-progress-delete = { $done } van { $of } verwijderen
files-progress-trash = { $done } van { $of } naar de prullenbak verplaatsen
files-progress-empty = Prullenbak legen: { $done } van { $of }
files-progress-undo = Ongedaan maken: { $done } van { $of }
files-progress-redo = Opnieuw uitvoeren: { $done } van { $of }
files-copy-failed = Niet alle bestanden konden worden gekopieerd
files-move-failed = Niet alle bestanden konden worden verplaatst
files-delete-failed = Niet alle bestanden konden worden verwijderd
files-trash-failed = Niet alle bestanden konden naar de prullenbak worden verplaatst
files-empty-failed = De prullenbak kon niet worden geleegd
files-undo-failed = De laatste wijziging kon niet ongedaan worden gemaakt
files-redo-failed = De wijziging kon niet opnieuw worden uitgevoerd
files-extract-here = Hier uitpakken
files-extract-to = Uitpakken naar { $name }/
files-compress = Comprimeren
files-progress-extract = { $name } wordt uitgepakt
files-progress-compress = Comprimeren naar { $name }
files-extract-failed = { $name } kon niet worden uitgepakt
files-extract-unsupported = { $name } heeft een formaat dat niet kan worden uitgepakt
files-extract-corrupt = { $name } is beschadigd en is niet uitgepakt
files-extract-unsafe = { $name } zou buiten zijn map schrijven en is niet uitgepakt
files-extract-no-space = Er is niet genoeg vrije ruimte om { $name } uit te pakken
files-extract-bomb = { $name } pakt uit tot veel meer dan het bevat en is niet uitgepakt
files-compress-failed = { $name } kon niet worden gemaakt
files-browse = Inhoud bekijken
files-progress-browse = { $name } wordt geopend
files-extract = Uitpakken
files-password = Wachtwoord
files-password-title = { $name } is versleuteld
files-password-wrong = Het wachtwoord voor { $name } is onjuist
files-password-body = Voer het wachtwoord in om het uit te pakken.
files-restore-failed = Niet alle bestanden konden worden teruggezet
files-rename-failed = { $name } kon niet worden hernoemd
files-create-failed = { $name } kon niet worden aangemaakt
files-clipboard-failed = Het klembord kon niet worden gebruikt
files-paste-empty = Er zijn geen bestanden om te plakken
files-nothing-to-undo = Er is niets om ongedaan te maken
files-nothing-to-redo = Er is niets om opnieuw uit te voeren
files-missing = { $path } bestaat niet
files-open-failed = { $name } kon niet worden geopend
files-sent-back = { $name } is opgeslagen op { $server }
files-send-back-failed = { $name } kon niet op { $server } worden opgeslagen
files-conflict-remote-title = { $name } is gewijzigd op { $server }
files-conflict-remote-body = Het is daar gewijzigd sinds het werd geopend. Vervangen door de hier opgeslagen versie, of die op de server houden?
files-keep-server = Die van de server houden
files-close-edits-title = { $count ->
    [one] Een bestand van een netwerklocatie is nog open
   *[other] { $count } bestanden van netwerklocaties zijn nog open
}
files-close-edits-body = Zodra het venster sluit, blijven wijzigingen eraan op deze computer en worden ze niet teruggestuurd.
files-open-with-failed = { $count ->
    [one] { $app } kon { $name } niet openen
   *[other] { $app } kon de { $count } items niet openen
}
files-terminal-failed = Er kon geen terminal worden geopend
files-properties-failed = De eigenschappen konden niet worden gelezen
files-trashed = { $count ->
    [one] { $name } is naar de prullenbak verplaatst
   *[other] { $count } items zijn naar de prullenbak verplaatst
}
files-prop-title = { $count ->
    [one] { $name }
   *[other] { $count } items
}
files-prop-name = Naam
files-prop-type = Type
files-prop-location = Locatie
files-prop-size = Grootte
files-prop-contents = { $size }, { $count ->
    [one] één item
   *[other] { $count } items
}
files-prop-modified = Gewijzigd
files-prop-permissions = Rechten
files-status-items = { $count ->
    [0] Geen items
    [one] Eén item
   *[other] { $count } items
}
files-status-selected = { $total ->
    [one] Eén item geselecteerd
   *[other] { $count ->
        [one] Eén van { $total } items geselecteerd
       *[other] { $count } van { $total } items geselecteerd
    }
}
files-status-size = { $selection } ({ $size })
files-reopen-tab = Gesloten tabblad heropenen
files-close-tab = Tabblad sluiten
