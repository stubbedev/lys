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

## run
agent-run = Een agent iets vragen en tonen wat die antwoordt
agent-run-help = Die werkt in het project van een map, in een nieuwe sessie als er geen is genoemd. Een aanroep die goedkeuring nodig heeft, wordt in een nieuwe sessie geweigerd, omdat er niemand is om te antwoorden. Wat de hulpmiddelen doen, staat in de foutuitvoer. Ctrl+C stopt die.
agent-run-prompt = Wat er wordt gevraagd
agent-run-input = Wat erbij hoort, zoals een diff
agent-run-project = De map om in te werken, de huidige als er geen is genoemd
agent-run-session = De id van een sessie om mee door te gaan, of het begin ervan
agent-run-model = Het model dat wordt gevraagd, als provider/model
agent-run-small-model = Het model dat titels en samenvattingen schrijft, als provider/model
agent-run-effort = Hoeveel het model nadenkt
agent-run-quiet = Alleen het laatste antwoord tonen
agent-run-approve-all = Elke aanroep van een hulpmiddel toestaan zonder te vragen, wat de instellingen ook zeggen; wat uw regels weigeren, blijft geweigerd
agent-run-example-1 = Naar het project in deze map vragen
agent-run-example-2 = Een bericht laten schrijven over wat git diff toont, via een pipe
agent-run-waits = wacht op goedkeuring: { $action }
agent-error-model = { $value } is geen model: schrijf het als provider/model
agent-error-no-prompt = er is geen prompt
agent-error-session-project = een sessie heeft al een project, dus er kan geen ander worden genoemd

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

## watch
agent-watch = De sessies tonen, nu en wanneer ze veranderen
