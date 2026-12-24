### lysctl config

config-summary = De instellingen van het bureaublad
config-service = de configuratie
config-param-path = De instelling of de sectie
config-label-setting = Instelling
config-label-value = Waarde
config-label-set-by = Ingesteld door
config-label-section = Sectie
config-label-what-it-is = Wat het is
config-not-overridden = niet overschreven
config-dropped = verwijderd
config-every-override = Alle overschrijvingen
config-error-no-section = er is geen sectie met de naam { $name }
config-error-not-set = { $path } is niet ingesteld
config-error-no-default = { $path } heeft geen standaardwaarde

## list
config-list = De instellingen tonen met hun waarden en waar ze vandaan komen
config-list-help = Een instelling is zoals het bureaublad haar levert ({ $default }), ingesteld door het configuratiebestand ({ $config }), of daarbovenop overschreven ({ $runtime }). API-sleutels en de headerwaarden van een AI-aanbieder worden verborgen.
config-list-under = Alleen de instellingen van deze sectie
config-list-empty = Zulke instellingen zijn er niet.

## get
config-get = De waarde van een instelling of van een hele sectie afdrukken
config-get-help = Wat dit afdrukt, neemt config set weer aan.
config-get-example-1 = afdrukken waar de balk staat
config-get-example-2 = alle instellingen van de klok afdrukken

## set
config-set = Een instelling bovenop het configuratiebestand overschrijven
config-set-help = Een instelling met tekst neemt de waarde zoals ze is, elke andere leest haar als YAML. Een draaiende shell volgt meteen.
config-set-value = De waarde, zoals get haar afdrukt
config-set-example-1 = de balk verplaatsen
config-set-example-2 = de sectie instellen die standaardinvoer bevat

## reset
config-reset = De overschrijving van een instelling verwijderen
config-reset-help = Dan geldt weer wat het configuratiebestand zegt, of anders de standaardwaarde.
config-reset-path = De instelling

## reset-all
config-reset-all = Alle overschrijvingen verwijderen
config-reset-all-help = Het configuratiebestand blijft zoals het is.
config-reset-all-confirm = Alle instellingen verwijderen die buiten het configuratiebestand zijn gewijzigd?

## sections
config-sections = De secties tonen waarin de instellingen staan
config-sections-empty = Er zijn geen secties.

## default
config-default = Afdrukken wat een instelling is zolang ze niet is ingesteld
config-default-help = Zonder PATH zijn het alle instellingen, als een configuratiebestand dat niets verandert.
config-default-example-1 = afdrukken waar de balk staat zolang hij niet is verplaatst
config-default-example-2 = alle instellingen met hun standaardwaarde in een bestand bewaren

## schema
config-schema = Het JSON-schema van het configuratiebestand afdrukken
config-schema-help = Een editor controleert en vult het bestand ermee aan. De shell bewaart een kopie naast het bestand, als schema.json.
