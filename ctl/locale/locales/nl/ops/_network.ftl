### lysctl network

network-summary = Hoe de computer verbonden is, en de opgeslagen verbindingen
network-param-connection = De naam of de UUID van een verbinding, zoals list die toont
network-after-sign-in = na het aanmelden
network-label-internet = Internet
network-label-over = Via
network-label-wired = Bekabeld
network-label-wifi = Wifi
network-label-gateway = Gateway
network-label-dns = DNS
network-error-no-connection = geen verbinding heet { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } verbindingen heten { $name }; noem er een bij haar UUID
    }
network-error-no-radio = deze computer heeft geen radio om uit te zetten

## status
network-status = Toon waarmee de computer verbonden is

## airplane
network-airplane = Toon of de vliegtuigmodus aan staat, of zet hem aan of uit
network-airplane-help = De vliegtuigmodus zet elke radio uit, waaronder wifi en Bluetooth. Zonder STATE wordt hij getoond.
network-airplane-state = Zet hem aan of uit, of wissel tussen beide

## list
network-list = Toon de opgeslagen verbindingen en markeer de actieve
network-list-empty = Er is geen verbinding opgeslagen.

## show
network-show = Toon een opgeslagen verbinding

## connect
network-connect = Breng een opgeslagen verbinding tot stand
network-connect-help = Het bureaublad vraagt om een wachtwoord dat niet opgeslagen is. Met een nieuw wifinetwerk maak je verbinding met wifi connect.

## disconnect
network-disconnect = Verbreek een verbinding, die opgeslagen blijft

## autoconnect
network-autoconnect = Toon of kies of een verbinding vanzelf tot stand komt
network-autoconnect-help = Zonder STATE wordt het getoond.
network-autoconnect-state = Laat haar vanzelf tot stand komen of niet, of wissel tussen beide

## proxy
network-proxy = Toon of kies hoe een verbinding haar proxy vindt
network-proxy-help = PROXY is { $none }, { $auto }, wat het netwerk vraagt, of het adres van een PAC-bestand. Zonder PROXY wordt de proxy getoond. Een wijziging geldt vanaf de volgende keer dat de verbinding tot stand komt.
network-proxy-proxy = Wat vanaf nu te gebruiken
network-proxy-none = Rechtstreeks verbinden
network-proxy-auto = Het netwerk vragen

## forget
network-forget = Verwijder een opgeslagen verbinding en haar wachtwoord
network-forget-confirm = De verbinding { $name } en haar wachtwoord vergeten?
network-forgot = { $name } vergeten

## watch
network-watch = Toon de status nu en telkens als hij verandert
