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

## run
agent-run = Interroga un agente e mostra ciò che risponde
agent-run-help = Lavora nel progetto di una cartella, in una nuova sessione se non ne è indicata una. Una chiamata che richiede un’approvazione viene negata in una nuova sessione, perché non c’è nessuno che risponda. Ciò che fanno gli strumenti è scritto nell’output di errore. Ctrl+C lo ferma.
agent-run-prompt = Che cosa chiedere
agent-run-input = Ciò che l’accompagna, come un diff
agent-run-project = La cartella in cui lavorare, quella attuale se omessa
agent-run-session = L’identificativo di una sessione da continuare, o il suo inizio
agent-run-model = Il modello da interrogare, come fornitore/modello
agent-run-small-model = Il modello che scrive titoli e riassunti, come fornitore/modello
agent-run-effort = Quanto riflette il modello
agent-run-quiet = Mostra solo l’ultima risposta
agent-run-approve-all = Consenti ogni chiamata agli strumenti senza chiedere, qualunque cosa dicano le impostazioni; ciò che le tue regole negano resta negato
agent-run-example-1 = Chiedi del progetto in questa cartella
agent-run-example-2 = Fai scrivere un messaggio su ciò che mostra git diff, ricevuto da una pipe
agent-run-waits = attende un’approvazione: { $action }
agent-error-model = { $value } non è un modello: scrivilo come fornitore/modello
agent-error-no-prompt = non c’è alcuna richiesta
agent-error-session-project = una sessione ha già un progetto, quindi non se ne può indicare un altro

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

## watch
agent-watch = Mostra le sessioni, ora e quando cambiano
