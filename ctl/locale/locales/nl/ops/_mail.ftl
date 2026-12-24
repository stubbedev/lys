### lysctl mail

mail-summary = De e-mail van de accounts: lezen, opbergen en versturen
mail-service = de e-maildienst
mail-client-service = het e-mailprogramma
mail-param-account = De naam, het adres of de id van een account
mail-param-any-account = { mail-param-account }; zonder opgave elk account
mail-param-message = Het nummer van een bericht, zoals list en search het tonen
mail-param-messages = De nummers van de berichten, zoals list en search ze tonen
mail-param-unread = Alleen ongelezen berichten
mail-param-flagged = Alleen gemarkeerde berichten
mail-param-attachments = Alleen berichten met bijlagen
mail-param-before = Alleen berichten ouder dan dit, om verder te gaan waar een lijst ophield
mail-param-limit = Hoeveel berichten er hoogstens getoond worden, tot 500
mail-param-part = Het deel van een bijlage, zoals show het toont
mail-param-any-part = { mail-param-part }; zonder opgave elke bijlage
mail-param-address = Een adres, kaal of zoals in ‘Ann <ann@example.org>’
mail-param-attach = Een bestand om bij te voegen, zo vaak als nodig
mail-param-text = Wat je wilt schrijven
mail-param-html = Hetzelfde als webpagina, voor wie e-mail zo leest; de platte tekst is ook nodig
mail-param-subject = Het onderwerp
mail-param-cc = Een adres dat een kopie krijgt, zo vaak als nodig
mail-param-bcc = Een adres dat een kopie krijgt zonder dat de anderen het zien, zo vaak als nodig
mail-param-from-identities = Het adres om vanaf te versturen; zonder opgave het eerste van identities
mail-param-from-original = Het adres om vanaf te versturen; zonder opgave het adres waar het bericht naartoe ging
mail-param-reply = Het bericht waarop dit antwoordt, bij welk gesprek het zich aansluit
mail-param-replaces = Het concept dat dit vervangt; het wordt met zijn bijlagen verwijderd
mail-param-all = Iedereen beantwoorden naar wie het bericht ging
mail-label-id = Id
mail-label-error = Fout
mail-label-unread = Ongelezen
mail-label-role = Rol
mail-label-message = Bericht
mail-label-from = Van
mail-label-to = Aan
mail-label-cc = Cc
mail-label-bcc = Bcc
mail-label-subject = Onderwerp
mail-label-part = Deel
mail-label-attachment = Bijlage
mail-no-account = Er is geen e-mailaccount ingesteld.
mail-looking = zoekt naar nieuwe e-mail
mail-unread = ongelezen
mail-flagged = gemarkeerd
mail-attachments = bijlagen
mail-saved = bewaard
mail-sent = verstuurd
mail-opened = geopend in het e-mailprogramma
mail-error-no-account = geen account heet { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } accounts heten { $name }; noem er een bij zijn id
}
mail-error-no-account-set-up = er is geen e-mailaccount ingesteld
mail-error-which-account = { $count ->
   *[other] er zijn { $count } accounts; noem het account dat je bedoelt
}
mail-error-no-folder = account { $account } heeft geen map met de naam { $name }
mail-error-find-message = bericht { $message } zoeken
mail-error-follow = { $name } volgen
mail-error-no-attachment = bericht { $message } heeft geen bijlage { $part }
mail-error-no-attachments = bericht { $message } heeft geen bijlagen
mail-error-find-folder = de doelmap vinden
mail-error-save = een bijlage opslaan
mail-error-save-file = de bijlage { $file } opslaan
mail-error-not-one-address = { $value } is niet precies één adres
mail-error-html-without-text = een bericht als webpagina heeft ook de platte tekst nodig, voor wie e-mail zo leest
mail-error-no-identity = geen account verstuurt vanaf { $address }

## accounts
mail-accounts = De accounts tonen en hoe ze verbonden zijn

## folders
mail-folders = De mappen tonen en hoeveel ongelezen berichten elke map bevat
mail-folders-empty = Er zijn geen mappen.

## identities
mail-identities = De adressen tonen waarvandaan e-mail verstuurd wordt
mail-identities-empty = Geen account verstuurt e-mail.

## sync
mail-sync = Nu naar nieuwe e-mail zoeken
mail-sync-help = Het keert terug zodra de accounts zijn gaan zoeken, niet pas als de e-mail er is.

## sign-in
mail-sign-in = Beginnen met aanmelden bij een account in een browser
mail-sign-in-help = Het toont het adres van de pagina waarop je je aanmeldt. Het account maakt verbinding zodra dat daar gedaan is; accounts toont de status.

## watch
mail-watch = Elk binnenkomend bericht tonen
mail-watch-example-1 = voor elk bericht één JSON-object per regel tonen

## watch-unread
mail-watch-unread = Tonen hoeveel ongelezen berichten een map bevat, telkens als dat verandert
mail-watch-unread-help = folders toont hoeveel elke map er nu bevat.

## list
mail-list = De nieuwste berichten van de postvakken IN of van een map tonen
mail-list-folder = De naam van een map, of de rol ervan, zoals archive of sent
mail-list-empty = Er zijn geen berichten.
mail-list-example-1 = de ongelezen berichten van alle postvakken IN tonen
mail-list-example-2 = de 50 nieuwste berichten in het archief van één account tonen
mail-list-example-3 = de berichten tonen na het bericht waarmee een lijst eindigde

## search
mail-search = De berichten tonen die bepaalde woorden bevatten, nieuwste eerst
mail-search-help = Elk woord moet in zijn geheel in het bericht staan.
mail-search-words = Waarnaar gezocht wordt
mail-search-empty = Geen bericht bevat dat.

## thread
mail-thread = De berichten tonen van het gesprek waar een bericht bij hoort
mail-thread-help = De eerste { $limit } worden getoond.

## show
mail-show = Een bericht tonen
mail-show-help = Het wordt als tekst getoond, ook als het als webpagina verstuurd is. Een ongelezen bericht blijft ongelezen.

## envelope
mail-envelope = Tonen wie een bericht aan wie stuurde, wanneer en waarover

## display
mail-display = Een bericht tonen zoals het e-mailprogramma het toont, met kopregels
mail-display-help = Scripts worden eruit gehaald. Afbeeldingen van het web worden weggelaten tenzij erom gevraagd wordt, wat de afzender laat weten dat het bericht gelezen is.
mail-display-remote = De afbeeldingen van het web ophalen

## raw
mail-raw = Een bericht tonen zoals het verstuurd is, met kopregels
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = een bericht als bestand bewaren

## attachment
mail-attachment = De inhoud van een bijlage tonen
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = een bijlage als bestand bewaren

## save
mail-save = De bijlagen van een bericht als bestanden opslaan
mail-save-help = Een bestand dat er al is, blijft staan, en de bijlage krijgt een nummer achter de naam.
mail-save-into = De doelmap; zonder opgave de huidige
mail-save-empty = Er is niets opgeslagen.
mail-save-example-1 = alle bijlagen daar opslaan
mail-save-example-2 = één bijlage hier opslaan

## mark
mail-mark = Berichten markeren als gelezen, ongelezen, gemarkeerd of niet gemarkeerd
mail-mark-mark = Hoe ze gemarkeerd worden
mail-mark-example-1 = twee berichten als gelezen markeren
mail-marked-read = { $count ->
    [one] { $count } bericht als gelezen gemarkeerd
   *[other] { $count } berichten als gelezen gemarkeerd
}
mail-marked-unread = { $count ->
    [one] { $count } bericht als ongelezen gemarkeerd
   *[other] { $count } berichten als ongelezen gemarkeerd
}
mail-marked-flagged = { $count ->
    [one] { $count } bericht gemarkeerd
   *[other] { $count } berichten gemarkeerd
}
mail-marked-unflagged = { $count ->
    [one] markering van { $count } bericht verwijderd
   *[other] markering van { $count } berichten verwijderd
}

## archive, trash, junk, move
mail-archive = Berichten naar het archief verplaatsen
mail-trash = Berichten naar de prullenbak verplaatsen
mail-junk = Berichten naar de map met ongewenste e-mail verplaatsen
mail-move = Berichten naar een map van hun account verplaatsen
mail-move-folder = De naam van de map, zoals folders die toont
mail-move-example-1 = een bericht terugzetten in het postvak IN
mail-moved = { $count ->
    [one] { $count } bericht { $folder ->
        [archive] naar het archief
        [trash] naar de prullenbak
        [junk] naar ongewenste e-mail
       *[other] naar { $folder }
    } verplaatst
   *[other] { $count } berichten { $folder ->
        [archive] naar het archief
        [trash] naar de prullenbak
        [junk] naar ongewenste e-mail
       *[other] naar { $folder }
    } verplaatst
}

## delete
mail-delete = Berichten voorgoed verwijderen, buiten de prullenbak om
mail-delete-confirm = { $count ->
    [one] { $count } bericht voorgoed verwijderen?
   *[other] { $count } berichten voorgoed verwijderen?
}
mail-deleted = { $count ->
    [one] { $count } bericht verwijderd
   *[other] { $count } berichten verwijderd
}

## send
mail-send = Een bericht versturen
mail-send-help = Het wordt verstuurd zoals het is, zonder venster om het na te kijken; compose opent er een.
mail-send-example-1 = een bestand versturen
mail-send-example-2 = de inhoud van een bestand versturen
mail-send-confirm = { $subject } versturen naar { $to }?

## send-reply
mail-send-reply = Een antwoord op een bericht versturen
mail-send-reply-help = Het bericht wordt onder de tekst geciteerd. Het antwoord wordt verstuurd zoals het is, zonder venster om het na te kijken; reply opent er een.
mail-send-reply-example-1 = iedereen beantwoorden naar wie het bericht ging
mail-send-reply-confirm = Een antwoord op bericht { $message } versturen?
mail-send-reply-confirm-all = Een antwoord versturen naar iedereen naar wie bericht { $message } ging?

## send-forward
mail-send-forward = Een bericht met zijn bijlagen doorsturen
mail-send-forward-help = Het bericht staat onder de tekst. Het wordt verstuurd zoals het is, zonder venster om het na te kijken; forward opent er een.
mail-send-forward-example-1 = een bericht doorgeven
mail-send-forward-confirm = Bericht { $message } doorsturen naar { $to }?

## drafts
mail-drafts = De concepten tonen, nieuwste eerst
mail-drafts-empty = Er zijn geen concepten.

## draft
mail-draft = Een concept tonen
mail-draft-help = open opent het in het e-mailprogramma, om er verder aan te werken.
mail-draft-message = Het nummer van een concept, zoals drafts het toont

## save-draft
mail-save-draft = Een bericht als concept bewaren, zonder het te versturen
mail-save-draft-example-1 = een bericht beginnen om later af te maken
mail-save-draft-example-2 = een concept opnieuw schrijven

## compose
mail-compose = Een nieuw bericht openen in het e-mailprogramma
mail-compose-text = Waarmee het bericht begint
mail-compose-example-1 = een bericht met een bestand beginnen

## open
mail-open = Een bericht openen in het e-mailprogramma
mail-open-help = Een concept opent om verder aan te schrijven.

## reply
mail-reply = Een antwoord beginnen in het e-mailprogramma

## forward
mail-forward = Beginnen met het doorsturen van een bericht in het e-mailprogramma
