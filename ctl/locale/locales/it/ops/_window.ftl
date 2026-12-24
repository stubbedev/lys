### lysctl window

window-summary = Le finestre: il loro focus, la loro posizione e come si mostra ciascuna
window-param-window = L’ID della finestra; se omesso, quella con il focus
window-param-id = L’ID della finestra
window-param-scratchpad = Il nome dello scratchpad
window-param-workspace = Lo spazio di lavoro
window-state-unresponsive = non risponde
window-state-urgent = urgente
window-state-floating = flottante
window-state-fullscreen = schermo intero
window-state-maximized = massimizzata
window-state-pinned = fissata
window-state-minimized = ridotta a icona
window-state-swallowed = inglobata
window-label-position = Posizione
window-label-process = Processo
window-subject = finestra { $window } di { $app }, { $title }
window-error-no-window = nessuna finestra { $window }
window-error-not-target = { $value } non è né l’ID di una finestra né una destinazione
window-state-help = Senza STATE lo stato viene stampato.
window-state-state = Attivarlo, disattivarlo o alternare tra i due
window-on-scrolling = Vale per uno spazio di lavoro a scorrimento.

## list
window-list = Elencare le finestre, prima le più vecchie, e segnare quella con il focus
window-list-empty = Non ci sono finestre.

## show
window-show = Mostrare una finestra

## pick
window-pick = Attendere un clic su una finestra e stamparne l’ID
window-pick-help = Esc annulla.

## icon
window-icon = Stampare l’icona che una finestra si è data, come PNG
window-icon-example-1 = salvare l’icona della finestra 7
window-icon-size = Il lato in pixel desiderato: viene stampata l’immagine più vicina

## focus
window-focus = Dare il focus a una finestra
window-focus-help = Una finestra su un altro spazio di lavoro viene mostrata lì, e una ridotta a icona ritorna. Oltre a un ID, WINDOW può essere left, right, up o down, last per la finestra che aveva il focus prima, urgent per una che chiede attenzione, floating o tiled per le finestre di quel tipo sullo spazio di lavoro, oppure parent e child per il gruppo attorno alla finestra con il focus e ritorno.
window-focus-example-1 = dare il focus alla finestra 7
window-focus-example-2 = dare il focus alla finestra a sinistra
window-focus-example-3 = tornare alla finestra che aveva il focus prima
window-focus-window = L’ID della finestra, o dove si trova
window-focus-left = la finestra a sinistra
window-focus-right = la finestra a destra
window-focus-up = la finestra sopra
window-focus-down = la finestra sotto
window-focus-last = la finestra che aveva il focus prima
window-focus-urgent = la finestra che chiede attenzione
window-focus-floating = le finestre flottanti
window-focus-tiled = le finestre affiancate
window-focus-parent = il gruppo attorno alla finestra con il focus
window-focus-child = di nuovo giù da un gruppo

## close
window-close = Chiedere a una finestra di chiudersi

## minimize
window-minimize = Nascondere una finestra con le sue finestre di dialogo

## restore
window-restore = Riportare una finestra ridotta a icona e darle il focus
window-restore-window = L’ID della finestra; se omesso, l’ultima ridotta a icona

## summon
window-summon = Portare qui la finestra di un’app e darle il focus, oppure avviare l’app
window-summon-example-1 = portare un terminale su questo spazio di lavoro, o aprirne uno
window-summon-app = Un’espressione regolare senza spazi a cui corrisponde l’ID dell’app
window-summon-command = Il comando di shell da eseguire se non c’è una finestra del genere

## float
window-float = Stampare o impostare se una finestra è flottante

## fullscreen
window-fullscreen = Stampare o impostare se una finestra copre la sua uscita
window-fullscreen-example-1 = mettere la finestra a schermo intero, o toglierla
window-fullscreen-example-2 = lasciare che un lettore video riempia il suo riquadro
window-fullscreen-fake = Lasciare la finestra dov’è e dirle soltanto che è a schermo intero

## maximize
window-maximize = Stampare o impostare se una finestra riempie l’area utilizzabile
window-maximize-help = { window-state-help } Una finestra massimizzata lascia visibili le barre.

## pin
window-pin = Stampare o impostare se una finestra resta su ogni spazio di lavoro
window-pin-help = { window-state-help } Una finestra affiancata diventa prima flottante.

## swallow
window-swallow = Stampare o impostare se una finestra nasconde il suo terminale
window-swallow-help = { window-state-help } È attivo per una finestra mostrata al posto del terminale da cui è stata avviata.

## move
window-move = Spostare una finestra
window-move-help = Al bordo del suo spazio di lavoro la finestra passa all’uscita vicina. Out la toglie dal suo gruppo.
window-move-way = In quale direzione, o fuori dal suo gruppo

## swap
window-swap = Scambiare una finestra con la vicina
window-swap-help = Ogni posto mantiene la sua dimensione.
window-swap-direction = In quale direzione

## resize
window-resize = Ingrandire o rimpicciolire una finestra
window-resize-example-1 = renderla più larga di 40 pixel e più bassa di 20
window-resize-width = I pixel da aggiungere alla larghezza
window-resize-height = I pixel da aggiungere all’altezza

## place
window-place = Rendere flottante una finestra su una parte dello schermo
window-place-help = Restore riporta la finestra dov’era prima, flottante o affiancata.
window-place-position = La parte dell’area utilizzabile

## move-to-workspace
window-move-to-workspace = Spostare una finestra su uno spazio di lavoro
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = mandare la finestra sullo spazio di lavoro 3
window-move-to-workspace-example-2 = portarla su un nuovo spazio di lavoro
window-move-to-workspace-follow = Mostrare quello spazio di lavoro, con il focus sulla finestra

## move-to-output
window-move-to-output = Spostare una finestra su un’uscita e darle lì il focus
window-move-to-output-output = L’uscita: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Spostare una finestra in uno scratchpad

## group
window-group = Racchiudere una finestra in un nuovo gruppo
window-group-layout = Come il gruppo dispone le sue finestre
window-group-ephemeral = Sciogliere il gruppo quando resta una sola finestra

## regroup
window-regroup = Cambiare la disposizione del gruppo di una finestra
window-regroup-help = Toggle-tabs passa dalle schede alla divisione precedente e viceversa, opposite tra le due divisioni.
window-regroup-layout = La nuova disposizione

## tab
window-tab = Mostrare una scheda del gruppo di schede più vicino attorno alla finestra con il focus
window-tab-tab = Il numero della scheda a partire da 1, next o prev
window-tab-wrap = Ricominciare dall’altra estremità dopo l’ultima scheda

## lock-tabs
window-lock-tabs = Tenere le nuove finestre fuori dal gruppo di schede più vicino attorno a una finestra
window-lock-tabs-state = Bloccare il gruppo, sbloccarlo o alternare tra i due

## equalize
window-equalize = Dare parti uguali alle finestre del gruppo di una finestra
window-equalize-all = Farlo per ogni gruppo dello spazio di lavoro

## consume
window-consume = Spostare una finestra nella colonna accanto
window-consume-help = { window-on-scrolling }
window-consume-side = Il lato in cui si trova la colonna

## expel
window-expel = Portare una finestra fuori in una colonna tutta sua
window-expel-help = { window-on-scrolling }

## center
window-center = Far scorrere la colonna di una finestra al centro dell’uscita
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Impostare la larghezza della colonna di una finestra
window-column-width-help = WIDTH è una parte dell’uscita come 50%, pixel come 800px, entrambi con + o - per cambiarla di tanto, oppure next e prev per i valori predefiniti della configurazione. { window-on-scrolling }
window-column-width-example-1 = occupare metà dell’uscita
window-column-width-example-2 = occuparne un decimo in più
window-column-width-example-3 = passare al valore predefinito successivo
window-column-width-width = La larghezza, o la modifica

## column-layout
window-column-layout = Mostrare le finestre della colonna di una finestra impilate o come schede
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = Come mostrarle

## set
window-set = Dare a una finestra una regola tutta sua finché non si chiude
window-set-help = KEY e VALUE sono quelli di una regola delle finestre nella configurazione di lys-wm, e prevalgono su ogni regola lì presente.
window-set-example-1 = rendere la finestra 7 trasparente
window-set-example-2 = darle un bordo rosso
window-set-key = La chiave della regola
window-set-value = Il suo valore, come nel file di configurazione

## cast
window-cast = Mostrare una finestra nelle trasmissioni dello schermo dinamiche
window-cast-help = Una trasmissione dello schermo dinamica prosegue senza interruzioni quando viene puntata su altro.
