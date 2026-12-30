### lysctl agent

agent-service = gli agenti di programmazione
agent-summary = Le sessioni degli agenti di programmazione e i loro modelli
agent-param-session = L’identificativo di una sessione, o il suo inizio
agent-unknown = sconosciuto
agent-label-session = Sessione
agent-label-title = Titolo
agent-label-project = Progetto
agent-label-model = Modello
agent-label-changed = Modificata
agent-label-cost = Costo
agent-label-window = Contesto
agent-label-output = Risposta più lunga
agent-label-reads = Un milione letti
agent-label-writes = Un milione scritti
agent-by-user = Tu
agent-by-agent = Agente
agent-by-session = Un’altra sessione
agent-empty = Non ci sono sessioni.
agent-models-empty = Non ci sono modelli. Aggiungi un fornitore nelle impostazioni.
agent-error-limit = non possono essere meno di zero
agent-error-none-deleted = nessuna sessione eliminata ha l’identificativo { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } sessioni eliminate hanno un identificativo che inizia con { $name }
    }

## list
agent-list = Elenca le sessioni, prima l’ultima modificata
agent-list-project = La cartella dell’unico progetto da elencare
agent-list-limit = Quante elencarne al massimo

## show
agent-show = Mostra ciò che è stato detto in una sessione

## rename
agent-rename = Dai un altro titolo a una sessione
agent-rename-title = Il titolo che avrà

## stop
agent-stop = Ferma ciò che una sessione sta facendo
agent-stop-help = Le richieste in attesa vengono scartate.

## delete
agent-delete = Elimina una sessione
agent-delete-help = lysctl agent restore la recupera per 30 giorni.

## restore
agent-restore = Recupera una sessione eliminata

## models
agent-models = Elenca i modelli che una sessione può usare
agent-models-help = Il costo di un modello è per un milione di token, in dollari statunitensi.
