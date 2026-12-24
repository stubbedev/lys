### lysctl wifi

wifi-summary = De draadloze netwerken rond de computer en de opgeslagen netwerken
wifi-connected = verbonden
wifi-saved = opgeslagen
wifi-new = nieuw
wifi-label-network = Netwerk
wifi-label-signal = Signaal
wifi-label-security = Beveiliging
wifi-label-wifi = Wifi
wifi-error-no-wifi = deze computer heeft geen wifi
wifi-error-off = wifi staat uit; wifi power zet het aan
wifi-error-not-in-range = het netwerk is niet binnen bereik: { $name }
wifi-error-passphrase-needed = een beveiligd netwerk heeft een wachtwoord nodig: { $name }; geef de wachtwoordzin op
wifi-error-open = een open netwerk neemt geen wachtwoord: { $name }
wifi-error-enterprise-sign-in = een niet-opgeslagen bedrijfsnetwerk meldt zich aan met EAP-instellingen: { $name }; maak verbinding via het netwerkmenu
wifi-error-enterprise-password = een bedrijfsnetwerk meldt zich aan met EAP-instellingen, niet met alleen een wachtwoord: { $name }; maak verbinding via het netwerkmenu
wifi-error-security-not-hidden = alleen een verborgen netwerk vertelt niet hoe het beveiligd is; geef aan dat het verborgen is, of laat de beveiliging weg
wifi-error-no-saved-network = geen opgeslagen netwerk heet { $name }

## status
wifi-status = Toon of wifi aan staat en met welk netwerk het verbonden is

## watch
wifi-watch = Toon de status nu en wanneer wifi van netwerk wisselt
wifi-watch-help = Een signaal dat alleen sterker of zwakker wordt, toont niets.

## power
wifi-power = Toon of wifi aan staat, of zet het aan of uit
wifi-power-help = Zonder STATE wordt de stand getoond.
wifi-power-state = Zet het aan of uit, of wissel tussen beide

## list
wifi-list = Toon de netwerken binnen bereik en de opgeslagen netwerken
wifi-list-help = De netwerken binnen bereik zijn de laatst gehoorde; scan luistert opnieuw.
wifi-list-empty = Er zijn geen netwerken.

## scan
wifi-scan = Zoek naar netwerken en toon die binnen bereik
wifi-scan-empty = Geen netwerk is binnen bereik.

## connect
wifi-connect = Maak verbinding met een netwerk
wifi-connect-help = Een opgeslagen netwerk heeft geen wachtwoordzin nodig; een opgegeven wachtwoordzin vervangt de opgeslagen. Met een netwerk dat zich aanmeldt met een account maak je eerst verbinding via het netwerkmenu, en daarna op naam.
wifi-connect-example-1 = maak verbinding met een netwerk en vraag om de wachtwoordzin
wifi-connect-example-2 = maak verbinding met een verborgen netwerk met de wachtwoordzin uit een bestand
wifi-connect-network = De naam van het netwerk
wifi-connect-passphrase = De wachtwoordzin van het netwerk
wifi-connect-hidden = Zoek een netwerk dat zijn naam verbergt
wifi-connect-security = Hoe een verborgen netwerk beveiligd is, { $default } als het een wachtwoordzin heeft

## disconnect
wifi-disconnect = Verlaat het netwerk, dat opgeslagen blijft
wifi-disconnected = verbroken

## forget
wifi-forget = Verwijder een opgeslagen netwerk en zijn wachtwoordzin
wifi-forget-network = De naam van een opgeslagen netwerk
wifi-forget-confirm = Het netwerk { $name } en zijn wachtwoordzin vergeten?
wifi-forgot = { $name } vergeten
