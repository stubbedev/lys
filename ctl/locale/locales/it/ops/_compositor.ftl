### lysctl compositor

compositor-summary = Il compositor lys-wm: la sua configurazione, le scorciatoie e le azioni
compositor-none = nessuno
compositor-label-binary = Eseguibile
compositor-label-protocol = Protocollo
compositor-label-config-problems = Problemi di configurazione
compositor-label-submap = Submap
compositor-label-overview = Panoramica
compositor-label-reduced-motion = Movimento ridotto
compositor-label-cast = Trasmissione schermo dinamica
compositor-label-problem = Problema
compositor-label-chord = Combinazione
compositor-label-action = Azione
compositor-label-flags = Opzioni
compositor-label-surface = Superficie
compositor-label-layer = Livello
compositor-label-keyboard = Tastiera
compositor-label-upgraded = Aggiornato
compositor-label-process = Processo
compositor-label-clients = Client
compositor-label-windows = Finestre
compositor-error-events-limited = gli eventi riguardano ogni finestra, e alcune non devono essere raggiunte

## status
compositor-status = Mostra lo stato del compositor

## binary
compositor-binary = Mostra il percorso del lys-wm eseguito dalla sessione

## reload
compositor-reload = Rileggi la configurazione ed elenca ciò che non è stato applicato
compositor-reload-help = Una configurazione illeggibile viene rifiutata e quella in uso resta.

## problems
compositor-problems = Elenca ciò che l’ultimo caricamento della configurazione non ha applicato
compositor-problems-empty = La configurazione è applicata per intero.
compositor-problems-refused = La configurazione è stata rifiutata e resta quella precedente.

## dismiss-notice
compositor-dismiss-notice = Nascondi l’avviso sullo schermo relativo alla configurazione o a un aggiornamento non riuscito

## dispatch
compositor-dispatch = Esegui azioni per nome, come fa una scorciatoia
compositor-dispatch-help = Ogni ACTION è un’azione con i suoi argomenti, tra virgolette. Vengono eseguite in ordine e tutte insieme, e si fermano alla prima che non riesce. https://stubbedev.github.io/lys/wm/actions le elenca; la maggior parte ha un comando proprio in window, workspace, output e input.
compositor-dispatch-action = Il nome di un’azione, seguito dai suoi argomenti
compositor-dispatch-example-1 = avvia un terminale dal compositor
compositor-dispatch-example-2 = avviane uno nello spazio di lavoro 3
compositor-dispatch-example-3 = mostra cosa ridisegna ogni fotogramma

## watch
compositor-watch = Mostra cosa accade finché lys-wm non termina
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc descrive gli eventi.
compositor-watch-event = Gli eventi da mostrare; se omessi, tutti
compositor-watch-snapshot = Mostra prima gli eventi che costruiscono lo stato attuale
compositor-watch-example-1 = mostra ogni evento, un oggetto JSON per riga
compositor-watch-example-2 = mostra la submap ora e a ogni cambiamento

## binds
compositor-binds = Elenca le scorciatoie da tastiera
compositor-binds-empty = La configurazione non assegna alcun tasto.

## submap
compositor-submap = Mostra o scegli la submap le cui scorciatoie sono attive
compositor-submap-default = Sono attive le scorciatoie predefinite.
compositor-submap-submap = Il nome della submap, o { $reset } per le scorciatoie predefinite
compositor-submap-example-1 = passa alle scorciatoie della submap resize
compositor-submap-example-2 = torna alle scorciatoie predefinite

## layers
compositor-layers = Elenca le barre, i pannelli e gli sfondi
compositor-layers-empty = Non ci sono superfici di livello.

## overview
compositor-overview = Mostra se la panoramica è aperta, oppure aprila e chiudila
compositor-overview-state = Aprila, chiudila o passa dall’una all’altra
compositor-overview-of = Le finestre da mostrare: quelle dello spazio di lavoro, dell’uscita o dell’app attiva
compositor-overview-example-1 = apri la panoramica, o chiudila
compositor-overview-example-2 = mostra ogni finestra dell’app attiva

## show-desktop
compositor-show-desktop = Sposta le finestre di lato per raggiungere il desktop, o riportale indietro
compositor-show-desktop-state = Spostale di lato, riportale indietro o passa dall’uno all’altro
compositor-show-desktop-all = Su ogni uscita invece che solo su quella sotto il puntatore

## cast
compositor-cast = Mostra cosa mostrano le trasmissioni schermo dinamiche
compositor-cast-help = I comandi cast di window e output le indirizzano verso uno.
compositor-cast-window = finestra { $window }
compositor-cast-output = uscita { $output }
compositor-cast-nothing = niente

## stop-cast
compositor-stop-cast = Non mostrare nulla nelle trasmissioni schermo dinamiche

## upgrade
compositor-upgrade = Sposta la sessione su un altro lys-wm, mantenendo le finestre
compositor-upgrade-help = Viene rifiutato, e la sessione resta com’era, quando un client non può essere mantenuto.
compositor-upgrade-binary = Il percorso del nuovo lys-wm
compositor-upgrade-notice = Mostra un rifiuto o un errore su ogni uscita finché non viene chiuso
compositor-upgrade-example-1 = passa al lys-wm installato
compositor-upgrade-unchanged = no, esegue già quel file

## exit
compositor-exit = Termina la sessione
compositor-exit-confirm = Terminare la sessione e chiudere tutte le finestre?
