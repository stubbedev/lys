### lysctl agent

agent-service = die Coding-Agenten
agent-summary = Die Sitzungen der Coding-Agenten und ihre Modelle
agent-param-session = Die ID einer Sitzung oder deren Anfang
agent-unknown = unbekannt
agent-label-session = Sitzung
agent-label-title = Titel
agent-label-project = Projekt
agent-label-model = Modell
agent-label-changed = Geändert
agent-label-cost = Kosten
agent-label-window = Kontext
agent-label-output = Längste Antwort
agent-label-reads = Eine Million gelesen
agent-label-writes = Eine Million geschrieben
agent-by-user = Sie
agent-by-agent = Agent
agent-by-session = Eine andere Sitzung
agent-empty = Es gibt keine Sitzungen.
agent-models-empty = Es gibt keine Modelle. Fügen Sie in den Einstellungen einen Anbieter hinzu.
agent-error-limit = es können nicht weniger als keine sein
agent-error-none-deleted = keine gelöschte Sitzung hat die ID { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } gelöschte Sitzungen haben eine ID, die mit { $name } beginnt
    }

## list
agent-list = Die Sitzungen auflisten, die zuletzt geänderte zuerst
agent-list-project = Der Ordner des einzigen Projekts, das aufgelistet wird
agent-list-limit = Wie viele höchstens aufgelistet werden

## show
agent-show = Ausgeben, was in einer Sitzung gesagt wurde

## rename
agent-rename = Einer Sitzung einen anderen Titel geben
agent-rename-title = Der Titel, den sie haben soll

## stop
agent-stop = Anhalten, was eine Sitzung gerade tut
agent-stop-help = Die Prompts, die darin warten, werden verworfen.

## delete
agent-delete = Eine Sitzung löschen
agent-delete-help = lysctl agent restore holt sie 30 Tage lang zurück.

## restore
agent-restore = Eine gelöschte Sitzung zurückholen

## models
agent-models = Die Modelle auflisten, die eine Sitzung nutzen kann
agent-models-help = Was ein Modell kostet, gilt für eine Million Token, in US-Dollar.
