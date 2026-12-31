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

## run
agent-run = Einen Agenten fragen und ausgeben, was er antwortet
agent-run-help = Er arbeitet im Projekt eines Ordners, in einer neuen Sitzung, wenn keine genannt ist. Ein Aufruf, der eine Genehmigung braucht, wird in einer neuen Sitzung abgelehnt, da niemand da ist, um zu antworten. Was die Werkzeuge tun, steht in der Standardfehlerausgabe. Strg+C hält ihn an.
agent-run-prompt = Was gefragt wird
agent-run-input = Was dazugehört, etwa ein Diff
agent-run-project = Der Ordner, in dem gearbeitet wird, ohne Angabe der aktuelle
agent-run-session = Die ID einer Sitzung, die fortgesetzt wird, oder deren Anfang
agent-run-model = Das Modell, das gefragt wird, als anbieter/modell
agent-run-small-model = Das Modell, das Titel und Zusammenfassungen schreibt, als anbieter/modell
agent-run-effort = Wie viel das Modell nachdenkt
agent-run-quiet = Nur die letzte Antwort ausgeben
agent-run-approve-all = Jeden Werkzeugaufruf ohne Nachfrage erlauben, was auch immer die Einstellungen sagen; was Ihre Regeln ablehnen, bleibt abgelehnt
agent-run-example-1 = Nach dem Projekt in diesem Ordner fragen
agent-run-example-2 = Eine Nachricht zu dem schreiben lassen, was git diff ausgibt und hineingeleitet wird
agent-run-waits = wartet auf eine Genehmigung: { $action }
agent-error-model = { $value } ist kein Modell: schreiben Sie anbieter/modell
agent-error-no-prompt = es gibt keinen Prompt
agent-error-session-project = eine Sitzung hat schon ein Projekt, ein anderes kann nicht angegeben werden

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

## watch
agent-watch = Die Sitzungen ausgeben, jetzt und wenn sie sich ändern
