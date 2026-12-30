### lysctl agent

agent-service = de programmeeragents
agent-summary = De sessies van de programmeeragents en hun modellen
agent-param-session = De id van een sessie, of het begin ervan
agent-unknown = onbekend
agent-label-session = Sessie
agent-label-title = Titel
agent-label-project = Project
agent-label-model = Model
agent-label-changed = Gewijzigd
agent-label-cost = Kosten
agent-label-window = Context
agent-label-output = Langste antwoord
agent-label-reads = Een miljoen gelezen
agent-label-writes = Een miljoen geschreven
agent-by-user = U
agent-by-agent = Agent
agent-by-session = Een andere sessie
agent-empty = Er zijn geen sessies.
agent-models-empty = Er zijn geen modellen. Voeg een provider toe in Instellingen.
agent-error-limit = er kunnen er niet minder dan nul zijn
agent-error-none-deleted = geen verwijderde sessie heeft de id { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } verwijderde sessies hebben een id die begint met { $name }
    }

## list
agent-list = De sessies tonen, de laatst gewijzigde eerst
agent-list-project = De map van het enige project om te tonen
agent-list-limit = Hoeveel er hoogstens worden getoond

## show
agent-show = Tonen wat er in een sessie is gezegd

## rename
agent-rename = Een sessie een andere titel geven
agent-rename-title = De titel die ze krijgt

## stop
agent-stop = Stoppen waar een sessie mee bezig is
agent-stop-help = De prompts die erin wachten, vervallen.

## delete
agent-delete = Een sessie verwijderen
agent-delete-help = lysctl agent restore haalt die 30 dagen lang terug.

## restore
agent-restore = Een verwijderde sessie terughalen

## models
agent-models = De modellen tonen die een sessie kan gebruiken
agent-models-help = Wat een model kost, is voor een miljoen tokens, in Amerikaanse dollars.
