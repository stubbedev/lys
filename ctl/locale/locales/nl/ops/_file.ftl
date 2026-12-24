### lysctl file

file-summary = De prullenbak, schijven, netwerklocaties en bestanden zoeken
file-service-drives = de schijvendienst
file-location-help = Een locatie is een pad, of zoals in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ of mtp://1-3/ voor wat ergens anders staat.
file-param-password = Het wachtwoord voor de server, in plaats van het wachtwoord dat de bestandsbeheerder bewaarde
file-param-file-or-folder = Een bestand of een map
file-param-drive = De naam van een schijf, het apparaat ervan, of waar hij is aangekoppeld
file-label-drive = Schijf
file-label-mounted-at = Aangekoppeld op
file-label-target = Doel
file-label-from = Van
file-label-trashed = Weggegooid
file-transferred = { $count ->
    [one] { $count } bestand naar { $to }
   *[other] { $count } bestanden naar { $to }
}
file-skipped = { $count ->
    [one] { $count } overgeslagen
   *[other] { $count } overgeslagen
}
file-written = { $size } naar { $path }
file-deleted = { $count ->
    [one] { $count } bestand verwijderd
   *[other] { $count } bestanden verwijderd
}
file-error-no-location = { $value } is geen locatie
file-error-find = { $value } vinden
file-error-part = een deel lezen vanaf 0 en van hoogstens { $longest } bytes
file-error-too-long = er is nog meer dan { $longest } bytes van over; lees een deel van die lengte
file-error-is-folder = { $path } is een map
file-error-read = { $path } lezen
file-error-not-regular = { $path } is geen bestand met een eigen inhoud
file-error-not-folder = { $path } is geen map
file-error-no-home = er is geen persoonlijke map
file-error-connect = verbinden met { $server }
file-error-auth = { $detail }; geef het wachtwoord, of laat de bestandsbeheerder het bewaren
file-error-host-key = { $detail }; maak eerst verbinding met de bestandsbeheerder om hem te vertrouwen
file-error-certificate = { $detail }; maak in plaats daarvan verbinding met de bestandsbeheerder om hem te vertrouwen
file-error-limit = de limiet { $limit } ligt niet tussen 1 en { $longest }
file-error-no-drive = geen schijf heet { $name }
file-error-several-drives = { $count ->
    [one] { $count } schijven heten { $name }; noem er één bij het apparaat
   *[other] { $count } schijven heten { $name }; noem er één bij het apparaat
}
file-error-encrypted = { $drive } is versleuteld; geef de wachtzin
file-error-not-removable = { $drive } is geen schijf om los te koppelen; file unmount koppelt hem af
file-error-no-shell = de shell, die { $drive } bereikt, draait niet
file-error-drive-gone = { $drive } is weg
file-error-busy = { $detail } door { $holders }
file-error-no-trashed = geen weggegooid bestand heet { $name }
file-error-several-trashed = { $count ->
    [one] { $count } weggegooide bestanden heten { $name }; noem er één bij de naam in de prullenbak
   *[other] { $count } weggegooide bestanden heten { $name }; noem er één bij de naam in de prullenbak
}
file-error-holds-unreachable = { $location } bevat bestanden die niet bereikt mogen worden
file-error-trash-unreachable = de prullenbak bevat bestanden die niet bereikt mogen worden

## search
file-search = Bestanden vinden op de woorden in hun naam
file-search-help = De beste overeenkomst komt eerst, onlangs gebruikte bestanden vóór de rest. Caches, builduitvoer en andere schijven blijven buiten beschouwing.
file-search-word = Een deel van de naam, ongeacht hoofdletters
file-search-in = De map om in te zoeken, anders de persoonlijke map
file-search-limit = Het hoogste aantal bestanden om te tonen
file-search-hidden = Ook in verborgen bestanden zoeken
file-search-empty = Geen bestand heet zo.
file-search-example-1 = de namen met beide woorden vinden

## open
file-open = Bestanden of links openen met de app die erbij hoort
file-open-help = app default vertelt welke app dat is, en app openers welke andere er zijn.
file-open-target = Een bestand of een link
file-open-app = Het ID of de naam van de app om te gebruiken
file-open-example-1 = een afbeelding met een andere app openen

## reveal
file-reveal = Bestanden geselecteerd tonen in de bestandsbeheerder

## list
file-list = Een map tonen, ook op een server of een telefoon
file-list-help = ls doet hetzelfde voor een map op deze computer. { file-location-help }
file-list-location = De map om te tonen
file-list-empty = De map is leeg.
file-list-example-1 = een map op een server tonen
file-list-example-2 = aanmelden met het wachtwoord uit een bestand

## read
file-read = Een bestand tonen, ook op een server of een telefoon
file-read-help = cat doet hetzelfde voor een bestand op deze computer. { ctl-content-help } Van een bestand langer dan { $mebibytes } MiB wordt een deel gelezen, dat een offset en een lengte aanwijzen; copy neemt het helemaal. { file-location-help }
file-read-location = Het bestand om te lezen
file-read-offset = Hoeveel bytes over te slaan
file-read-length = Het hoogste aantal bytes om te lezen, anders alles wat over is
file-read-example-1 = een bestand op een server tonen
file-read-example-2 = een deel van een bestand tonen

## write
file-write = Een tekst naar een bestand schrijven
file-write-help = Hij neemt in één keer de plaats in van alles wat het bestand bevatte: wie het bestand leest, krijgt de oude tekst of de nieuwe. De mappen die nodig zijn, worden gemaakt.
file-write-text = Wat te schrijven
file-write-path = Het bestand om te schrijven
file-write-confirm = { $size } naar { $path } schrijven, in plaats van wat het bevat?
file-write-example-1 = schrijven wat een ander bestand bevat

## copy and move
file-transfer-to = De map om ze in te zetten
file-transfer-existing = Wat te doen als een naam al bestaat
file-transfer-confirm = Vervangen wat dezelfde naam heeft in { $to }?
file-transfer-example-1 = een bestand naar een server sturen
file-transfer-example-2 = de foto’s van een telefoon ophalen
file-copy = Bestanden kopiëren naar of van een server, een telefoon of een schijf
file-copy-help = cp doet hetzelfde tussen twee mappen van deze computer. Er wordt niets overschreven, tenzij wat er al is vervangen moet worden. { file-location-help }
file-move = Bestanden verplaatsen naar of van een server, een telefoon of een schijf
file-move-help = mv doet hetzelfde tussen twee mappen van deze computer. Wat niet hernoemd kan worden, wordt helemaal gekopieerd voordat het origineel wordt verwijderd. Er wordt niets overschreven, tenzij wat er al is vervangen moet worden. { file-location-help }

## trash
file-trash = Bestanden in de prullenbak gooien
file-trash-help = Elk bestand gaat naar de prullenbak van de schijf waarop het staat, en restore haalt het terug.

## list-trash
file-list-trash = Tonen wat er in de prullenbak van elke schijf zit
file-list-trash-empty = De prullenbak is leeg.

## restore
file-restore = Bestanden uit de prullenbak terugzetten waar ze stonden
file-restore-help = Wat er inmiddels staat, wordt niet overschreven.
file-restore-file = De naam in de prullenbak, zoals list-trash die toont, of het pad dat het had

## empty-trash
file-empty-trash = Alles in de prullenbak voorgoed verwijderen
file-empty-trash-confirm = Alles in de prullenbak voorgoed verwijderen?

## list-drives
file-list-drives = De schijven en telefoons tonen en de aangekoppelde markeren
file-list-drives-empty = Er is geen schijf aangesloten.

## mount
file-mount = Een schijf aankoppelen en ontgrendelen als hij versleuteld is
file-mount-passphrase = Wat een versleutelde schijf ontgrendelt
file-mount-example-1 = een schijf aankoppelen op naam
file-mount-example-2 = om de wachtzin vragen en een versleutelde aankoppelen

## unmount
file-unmount = Een schijf afkoppelen, die aangesloten blijft

## eject
file-eject = Een schijf afkoppelen en uitzetten, om hem los te koppelen

## watch
file-watch = Elke schijf nu tonen en wanneer hij wordt aangesloten, aangekoppeld of verdwijnt
