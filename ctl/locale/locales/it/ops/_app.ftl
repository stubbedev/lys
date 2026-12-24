### lysctl app

app-summary = Le app installate, e quale apre cosa
app-param-app = L’id o il nome di un’app, come li mostra list
app-param-type = Un tipo come image/png, l’estensione di un file come .png, o l’inizio di un link come https:
app-label-comment = Commento
app-label-command = Comando
app-label-opens = Apre
app-label-action = Azione
app-no-opener = nessuna app apre { $type }
app-error-action-and-target = un’azione non apre file: indica una destinazione o un’azione, non entrambe
app-error-reach-portal = raggiungere il portale, che conserva le proprie app predefinite
app-error-unknown-ending = non si conosce nessun tipo di file che finisca in { $ending }
app-error-not-type = { $value } non è un tipo come image/png, .png o https:

## list
app-list = Elenca le app
app-list-all = Elenca anche le app che i menu tralasciano
app-list-empty = Non ci sono app.

## show
app-show = Mostra un’app, il suo comando e le sue azioni

## start
app-start = Avvia un’app, su file o link se indicati
app-start-help = L’app sopravvive al terminale da cui viene avviata.
app-start-example-1 = apri un link in Firefox
app-start-example-2 = avviala con una delle azioni elencate da show
app-start-target = Un file o un link da aprire
app-start-action = Una delle azioni dell’app

## run
app-run = Esegui un comando che sopravvive al terminale
app-run-help = Il comando viene eseguito senza shell e senza input né output, nella cartella corrente. Metti -- davanti a un comando che ha opzioni proprie.
app-run-example-1 = riproduci un file finché mpv non viene chiuso
app-run-example-2 = esegui una riga di shell
app-run-command = Il programma, poi i suoi argomenti

## openers
app-openers = Elenca le app che aprono un tipo e segna quella predefinita
app-openers-example-1 = elenca cosa apre un documento PDF
app-openers-empty = Nessuna app apre questo tipo.

## default
app-default = Stampa o imposta l’app che apre un tipo
app-default-help = Senza APP viene stampata quella predefinita.
app-default-example-1 = stampa cosa apre un documento PDF
app-default-example-2 = apri i link in Firefox
app-default-app = L’id o il nome dell’app da usare d’ora in poi

## reset-default
app-reset-default = Lascia di nuovo al sistema la scelta dell’app che apre un tipo
