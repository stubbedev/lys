### lysctl wm

wm-summary = Il compositor lys-wm: la sua configurazione, le scorciatoie e le azioni
wm-none = nessuno
wm-label-binary = Eseguibile
wm-label-protocol = Protocollo
wm-label-config-problems = Problemi di configurazione
wm-label-submap = Submap
wm-label-overview = Panoramica
wm-label-reduced-motion = Movimento ridotto
wm-label-cast = Trasmissione schermo dinamica
wm-label-problem = Problema
wm-label-chord = Combinazione
wm-label-action = Azione
wm-label-flags = Opzioni
wm-label-surface = Superficie
wm-label-layer = Livello
wm-label-keyboard = Tastiera
wm-label-upgraded = Aggiornato
wm-label-process = Processo
wm-label-clients = Client
wm-label-windows = Finestre
wm-error-events-limited = gli eventi riguardano ogni finestra, e alcune non devono essere raggiunte

## status
wm-status = Mostra lo stato del compositor

## binary
wm-binary = Mostra il percorso del lys-wm eseguito dalla sessione

## reload
wm-reload = Rileggi la configurazione ed elenca ciò che non è stato applicato
wm-reload-help = Una configurazione illeggibile viene rifiutata e quella in uso resta.

## problems
wm-problems = Elenca ciò che l’ultimo caricamento della configurazione non ha applicato
wm-problems-empty = La configurazione è applicata per intero.
wm-problems-refused = La configurazione è stata rifiutata e resta quella precedente.

## dismiss-notice
wm-dismiss-notice = Nascondi l’avviso sullo schermo relativo alla configurazione o a un aggiornamento non riuscito

## dispatch
wm-dispatch = Esegui azioni per nome, come fa una scorciatoia
wm-dispatch-help = Ogni ACTION è un’azione con i suoi argomenti, tra virgolette. Vengono eseguite in ordine e tutte insieme, e si fermano alla prima che non riesce. https://stubbedev.github.io/lys/wm/actions le elenca; la maggior parte ha un comando proprio in window, workspace, output e input.
wm-dispatch-action = Il nome di un’azione, seguito dai suoi argomenti
wm-dispatch-example-1 = avvia un terminale dal compositor
wm-dispatch-example-2 = avviane uno nello spazio di lavoro 3
wm-dispatch-example-3 = mostra cosa ridisegna ogni fotogramma

## watch
wm-watch = Mostra cosa accade finché lys-wm non termina
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc descrive gli eventi.
wm-watch-event = Gli eventi da mostrare; se omessi, tutti
wm-watch-snapshot = Mostra prima gli eventi che costruiscono lo stato attuale
wm-watch-example-1 = mostra ogni evento, un oggetto JSON per riga
wm-watch-example-2 = mostra la submap ora e a ogni cambiamento

## binds
wm-binds = Elenca le scorciatoie da tastiera
wm-binds-empty = La configurazione non assegna alcun tasto.

## submap
wm-submap = Mostra o scegli la submap le cui scorciatoie sono attive
wm-submap-default = Sono attive le scorciatoie predefinite.
wm-submap-submap = Il nome della submap, o { $reset } per le scorciatoie predefinite
wm-submap-example-1 = passa alle scorciatoie della submap resize
wm-submap-example-2 = torna alle scorciatoie predefinite

## layers
wm-layers = Elenca le barre, i pannelli e gli sfondi
wm-layers-empty = Non ci sono superfici di livello.

## overview
wm-overview = Mostra se la panoramica è aperta, oppure aprila e chiudila
wm-overview-state = Aprila, chiudila o passa dall’una all’altra
wm-overview-of = Le finestre da mostrare: quelle dello spazio di lavoro, dell’uscita o dell’app attiva
wm-overview-example-1 = apri la panoramica, o chiudila
wm-overview-example-2 = mostra ogni finestra dell’app attiva

## show-desktop
wm-show-desktop = Sposta le finestre di lato per raggiungere il desktop, o riportale indietro
wm-show-desktop-state = Spostale di lato, riportale indietro o passa dall’uno all’altro
wm-show-desktop-all = Su ogni uscita invece che solo su quella sotto il puntatore

## cast
wm-cast = Mostra cosa mostrano le trasmissioni schermo dinamiche
wm-cast-help = I comandi cast di window e output le indirizzano verso uno.
wm-cast-window = finestra { $window }
wm-cast-output = uscita { $output }
wm-cast-nothing = niente

## stop-cast
wm-stop-cast = Non mostrare nulla nelle trasmissioni schermo dinamiche

## upgrade
wm-upgrade = Sposta la sessione su un altro lys-wm, mantenendo le finestre
wm-upgrade-help = Viene rifiutato, e la sessione resta com’era, quando un client non può essere mantenuto.
wm-upgrade-binary = Il percorso del nuovo lys-wm
wm-upgrade-notice = Mostra un rifiuto o un errore su ogni uscita finché non viene chiuso
wm-upgrade-example-1 = passa al lys-wm installato
wm-upgrade-unchanged = no, esegue già quel file

## exit
wm-exit = Termina la sessione
wm-exit-confirm = Terminare la sessione e chiudere tutte le finestre?
