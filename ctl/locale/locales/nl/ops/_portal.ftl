### lysctl portal

portal-summary = Wat apps via het bureaubladportaal is toegestaan, en de dialogen ervan
portal-service-permissions = de toestemmingsopslag
portal-service-dialogs = de portaaldialogen
portal-accepted = geaccepteerd
portal-declined = geweigerd
portal-label-table = Tabel
portal-label-entry = Item
portal-label-granted = Toegestaan
portal-error-no-image = de dialoog { $dialog } toont geen afbeelding

## list-permissions
portal-list-permissions = Tonen wat elke app via het portaal is toegestaan
portal-list-permissions-help = Het toont de schermen die een app opnieuw mag delen, haar apparaten, haar sneltoetsen en alles wat ze verder heeft gevraagd.
portal-list-permissions-empty = Geen enkele app is iets toegestaan.

## revoke-permission
portal-revoke-permission = Intrekken wat een app is toegestaan
portal-revoke-permission-help = De app moet het opnieuw vragen. Zonder item trekt het alles in de tabel in.
portal-revoke-permission-app = De ID van een app, zoals list-permissions die toont
portal-revoke-permission-table = De tabel waarin de toestemming staat
portal-revoke-permission-entry = Het item in de tabel, zoals camera
portal-revoke-permission-example-1 = de camera intrekken
portal-revoke-permission-example-2 = elk scherm intrekken dat opnieuw gedeeld mag worden
portal-revoked = ingetrokken
portal-permissions = { $count ->
    [one] toestemming
   *[other] toestemmingen
}

## show-dialog
portal-show-dialog = Een dialoog van het portaal tonen, zoals wanneer een app erom vraagt
portal-show-dialog-help = Met het antwoord gebeurt niets, behalve dat het wordt afgedrukt: geen app krijgt een bestand, een scherm of een toestemming. Het is bedoeld om een thema uit te proberen of aan de dialogen te werken.
portal-show-dialog-dialog = De dialoog die getoond wordt
portal-show-dialog-image = De afbeelding in de achtergronddialoog
portal-show-dialog-example-1 = de dialoog tonen die bestanden opent
portal-show-dialog-example-2 = de dialoog tonen waarmee een app de achtergrond instelt
