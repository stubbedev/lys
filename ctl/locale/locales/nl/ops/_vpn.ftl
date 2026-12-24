### lysctl vpn

vpn-summary = De opgeslagen vpn’s, en ze aan- en uitzetten
vpn-service = de vpn-service
vpn-param-vpn = De naam of de UUID van een vpn, zoals list die toont
vpn-label-vpn = VPN
vpn-error-no-vpn = geen vpn heet { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } vpn’s heten { $name }; noem er een bij zijn UUID
    }

## status
vpn-status = Toon of er een vpn actief is, en welke

## list
vpn-list = Toon de opgeslagen vpn’s en markeer de actieve
vpn-list-empty = Er is geen vpn opgeslagen.

## show
vpn-show = Toon een opgeslagen vpn

## connect
vpn-connect = Zet een opgeslagen vpn aan
vpn-connect-help = Het bureaublad vraagt om een wachtwoord dat niet opgeslagen is. Er wordt gewacht op een aanmelding in de browser.

## disconnect
vpn-disconnect = Zet een vpn uit, die opgeslagen blijft

## complete-sign-in
vpn-complete-sign-in = Geef het antwoord van de browser door aan de vpn-aanmelding die erop wacht
vpn-complete-sign-in-help = Het bureaublad voert dit uit wanneer een browser aan het eind van een aanmelding naar een globalprotectcallback:-adres gestuurd wordt.
vpn-complete-sign-in-uri = Het adres waarnaar de browser gestuurd is

## watch
vpn-watch = Toon de status nu en telkens als hij verandert
