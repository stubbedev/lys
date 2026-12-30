### lysctl account

account-summary = De accounts van de mail, de agenda’s en de contacten
account-service = de accountsdienst
account-label-provider = Aanbieder
account-label-services = Gebruikt voor
account-label-imap = Inkomende server
account-label-smtp = Uitgaande server
account-label-caldav = Agenda’s
account-label-carddav = Contacten
account-label-synced = Laatst gesynchroniseerd
account-label-client = Client-id
account-label-guide = Handleiding
account-param-service = De dienst
account-param-password = Het wachtwoord van het account
account-empty = Er is geen account ingesteld.

## list
account-list = De accounts tonen en hoe het met hun diensten gaat

## show
account-show = Een account met zijn servers tonen

## add
account-add = Een account toevoegen met zijn adres
account-add-help = De servers worden gezocht; alleen wat niet gevonden wordt moet je opgeven. Een account van Google of Microsoft 365 heeft geen wachtwoord nodig: meld je daarna aan met sign-in.
account-add-example = mail en agenda’s instellen en naar het wachtwoord vragen
account-add-address = Het mailadres
account-add-name = Hoe het account heet, zonder opgave zijn adres
account-add-person = Je naam, zoals ontvangers die zien
account-add-service = Waarvoor het account gebruikt wordt, zo vaak als nodig; zonder opgave voor mail
account-add-mail-server = De { $protocol }-server, als HOST of HOST:POORT; de poort van STARTTLS kiest dat
account-add-dav-server = Het https-adres van de { $protocol }-server
account-add-username = De gebruikersnaam op de servers, zonder opgave het adres
account-added = toegevoegd
account-added-sign-in = toegevoegd; sign-in meldt je aan
account-error-no-server = er is geen { $protocol }-server gevonden voor { $address }; geef hem op met { $flag }
account-error-no-password = dit account heeft zijn wachtwoord nodig: { $flag }
account-error-bad-server = { $value } is geen HOST of HOST:POORT
account-error-bad-name = { $name } heeft geen letters a tot z of cijfers
account-error-taken = er is al een account met de id { $name }

## remove
account-remove = Een account vergeten met zijn wachtwoorden en aanmelding
account-remove-confirm = Het account { $name } met zijn wachtwoorden vergeten?
account-removed = vergeten

## use
account-use = Een dienst van een account aan- of uitzetten
account-use-help = Een server die daarvoor ontbreekt wordt gezocht. Staat de aanmelding de dienst nog niet toe, dan vraagt de volgende sign-in erom.
account-use-state = Of het account daarvoor gebruikt wordt

## password
account-password = Het wachtwoord van een account wijzigen
account-password-service = Alleen voor deze dienst, die dan een eigen wachtwoord heeft
account-password-kept = wachtwoord bewaard

## sign-in
account-sign-in = Beginnen met aanmelden bij een account in een browser
account-sign-in-help = Het toont het adres van de pagina waarop je je aanmeldt. De diensten van het account maken verbinding zodra dat daar gedaan is; list toont hoe het met ze gaat.

## sync
account-sync = Een account nu synchroniseren
account-sync-help = Het keert terug zodra de diensten van het account zijn gaan zoeken, niet pas als ze klaar zijn; list toont hoe het met ze gaat.
account-syncing = zoekt naar wijzigingen

## clients
account-clients = De OAuth-clients tonen waarmee accounts zich aanmelden
account-clients-empty = Bij geen aanbieder meld je je zo aan.

## set-client
account-set-client = De OAuth-client van een aanbieder instellen
account-set-client-help = lys heeft geen eigen client. clients toont de handleiding om er een te krijgen.
account-set-client-provider = De aanbieder, zoals clients hem toont
account-set-client-id = De client-id
account-set-client-secret = Het clientgeheim, als de aanbieder er een geeft

## watch
account-watch = De accounts en hun toestand tonen, nu en wanneer dat verandert
