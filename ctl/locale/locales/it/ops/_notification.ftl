### lysctl notification

notification-summary = Le notifiche e il Non disturbare
notification-service = il servizio delle notifiche
notification-param-id = L’ID di una notifica, come lo mostra list
notification-param-summary = Il suo titolo, su una riga
notification-param-body = Cosa dice sotto il titolo
notification-param-app = Il nome dell’app da cui proviene, invece del programma che la invia
notification-param-icon = Il nome di un’icona o il percorso di un’immagine
notification-param-urgency = Quanto è importante
notification-label-arrived = Arrivata
notification-label-summary = Titolo
notification-label-body = Testo
notification-label-actions = Azioni
notification-label-notifications = Notifiche
notification-label-on-screen = Sullo schermo
notification-label-dnd = Non disturbare
notification-label-because = Motivo
notification-label-until = Fino a
notification-until = fino a
notification-error-no-notification = non c’è nessuna notifica { $id }
notification-error-until-state = un orario di fine attiva il Non disturbare, quindi non ammette altro stato che { $on }
notification-error-action = serve KEY=LABEL oppure un’etichetta
notification-error-timeout = il tempo { $timeout } non è maggiore di zero
notification-error-no-action = serve un’azione, cioè un pulsante da premere
notification-error-unanswered = nessuno ha premuto un pulsante della notifica

## list
notification-list = Elenca le notifiche arrivate, dalla più recente
notification-list-help = Una notifica che un’app invia come transitoria compare una volta e non viene conservata.
notification-list-limit = Quante notifiche elencare
notification-list-match = Elenca solo quelle con questo testo nell’app, nel titolo o nel testo, senza distinguere maiuscole e minuscole
notification-list-empty = Non ci sono notifiche.
notification-list-example-1 = elenca le ultime cinque che parlano di una fattura

## show
notification-show = Mostra una notifica per intero, con le sue azioni

## status
notification-status = Mostra quante notifiche ci sono e il Non disturbare

## create
notification-create = Invia una notifica e stampa il suo ID
notification-create-help = Una notifica critica resta finché non viene chiusa e supera il Non disturbare, a meno che le impostazioni non la trattengano.
notification-create-timeout = Quanto resta, invece del tempo indicato dalle impostazioni
notification-create-example-1 = avvisa che un backup è terminato
notification-create-example-2 = avverti che un disco è pieno

## ask
notification-ask = Invia una notifica con pulsanti e stampa la chiave di quello premuto
notification-ask-help = Una notifica che viene invece chiusa, o a cui non si risponde in tempo, termina il comando con lo stato { $status }. { $default } è la chiave di un clic sulla notifica stessa.
notification-ask-timeout = Quanto aspettare una risposta, invece di aspettare finché arriva
notification-ask-action = Un pulsante, come KEY=LABEL o solo un’etichetta
notification-ask-example-1 = stampa yes o no
notification-ask-example-2 = aspetta un minuto che venga premuto

## invoke
notification-invoke = Scegli un’azione di una notifica, come premendo il suo pulsante
notification-invoke-help = L’app che l’ha inviata deve essere ancora in esecuzione. { $default } è un clic sulla notifica stessa.
notification-invoke-action = La chiave dell’azione, come la stampa show
notification-invoke-example-1 = apri ciò di cui parla la notifica 12

## dismiss
notification-dismiss = Chiudi le notifiche e dimenticale

## clear
notification-clear = Chiudi tutte le notifiche e dimenticale
notification-clear-confirm = Dimenticare per sempre tutte le notifiche?

## dnd
notification-dnd = Stampa, imposta o commuta il Non disturbare
notification-dnd-help = Finché è attivo, le notifiche vengono conservate senza essere mostrate.
notification-dnd-state = Se vuoi essere lasciato in pace, invece di stamparlo
notification-dnd-until = Attivalo fino a un’ora del giorno come 17:30, o per un po’ come 1h
notification-dnd-example-1 = attivalo, o disattivalo se è attivo
notification-dnd-example-2 = attivalo fino alle cinque e mezza
notification-dnd-example-3 = attivalo per 45 minuti

## watch
notification-watch = Stampa ciò che status mostra ora e ogni volta che cambia

## incoming
notification-incoming = Stampa ogni notifica che arriva
notification-incoming-help = Anche una che ne sostituisce un’altra viene stampata, con lo stesso ID, ma nessuna che un’app invia come transitoria.
