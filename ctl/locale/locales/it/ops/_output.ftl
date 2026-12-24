### lysctl output

output-summary = Le uscite: il loro focus, l’alimentazione, la luce e ciò che mostrano
output-service-brightness = il servizio di luminosità
output-service-auto-brightness = la luminosità automatica
output-service-night-light = la luce notturna
output-empty = Non ci sono uscite.
output-until-reload = Vale finché lys-wm non rilegge la configurazione.
output-when-enabled = Un’uscita disattivata lo applica non appena viene attivata.
output-param-name = Il nome dell’uscita
output-param-or-focused = Il nome dell’uscita; se omesso, quella attiva
output-param-or-all = Il nome dell’uscita; se omesso, tutte
output-param-toward = L’uscita: { ctl-toward-output }
output-label-mode = Modalità
output-label-scale = Scala
output-label-position = Posizione
output-label-rotation = Rotazione
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Errore dello shader
output-label-frames = Fotogrammi
output-is-primary = principale
output-mirrors = replica { $output }
output-disabled = disattivata
output-preferred = preferita
output-not-supported = non supportato
output-error-scale = { $value } non è una scala maggiore di 0
output-error-zoom = { $value } non è né in, né out, né reset, né un fattore
output-error-not-dimmable = nessuna uscita regolabile si chiama { $name }
output-error-focus-unknown = non si sa quale uscita abbia il focus; indicane una

## list
output-list = Elenca le uscite e segna quella attiva

## show
output-show = Mostra un’uscita

## focus
output-focus = Porta il focus su un’uscita e sulla finestra attiva al suo interno

## power
output-power = Accendi o spegni le uscite
output-power-help = Un’uscita spenta mantiene le sue finestre, e solo questo comando la riaccende.
output-power-state = Accendile, spegnile o passa all’altro stato
output-power-example-1 = spegni tutte le uscite
output-power-example-2 = spegnine una, o riaccendila

## modes
output-modes = Elenca le modalità che le uscite possono mostrare e segna quelle attuali
output-modes-help = Elenca anche le uscite disattivate.

## mode
output-mode = Imposta la dimensione e la frequenza di aggiornamento di un’uscita
output-mode-help = modes elenca ciò che un’uscita può mostrare. { output-when-enabled } { output-until-reload }
output-mode-mode = La dimensione in pixel e, dopo una @, la frequenza di aggiornamento in hertz; se omessa, la più veloce
output-mode-example-1 = mostra quella dimensione a 144 hertz
output-mode-example-2 = mostra quella dimensione alla massima velocità dell’uscita

## scale
output-scale = Imposta quanto grande disegna un’uscita
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Quante volte la dimensione dei suoi pixel, da 0.25 a 10
output-scale-example-1 = disegna una volta e mezza più grande

## rotate
output-rotate = Ruota o capovolgi ciò che mostra un’uscita
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = Di quanto è ruotata in senso antiorario, in gradi; una capovolta, dopo essere specchiata da sinistra a destra
output-rotate-example-1 = mostralo su un monitor posto in verticale

## enable
output-enable = Riporta nella disposizione un’uscita disattivata

## disable
output-disable = Togli un’uscita dalla disposizione
output-disable-help = I suoi spazi di lavoro passano a un’altra uscita, cosa che power off non fa. L’ultima uscita che mostra il desktop resta. { output-until-reload }

## primary
output-primary = Rendi un’uscita quella principale

## clear-primary
output-clear-primary = Non lasciare nessuna uscita principale

## mirror
output-mirror = Fai mostrare a un’uscita ciò che mostra un’altra
output-mirror-shown = Il nome dell’uscita che replica
output-mirror-example-1 = mostra lo schermo del portatile sul proiettore

## unmirror
output-unmirror = Restituisci i suoi spazi di lavoro a un’uscita che ne replica un’altra

## create
output-create = Aggiungi un’uscita virtuale e mostrane il nome
output-create-mode = La dimensione in pixel e, dopo una @, la frequenza di aggiornamento in hertz se non è 60
output-create-name = Il nome; se omesso, lo sceglie lys-wm
output-create-scale = La scala; se omessa, quella della configurazione
output-create-example-1 = aggiungi un’uscita da condividere o trasmettere
output-create-example-2 = aggiungine una per un tablet

## remove
output-remove = Rimuovi un’uscita virtuale
output-remove-help = I suoi spazi di lavoro passano a un’altra uscita, come quando si scollega un cavo.

## zoom
output-zoom = Ingrandisci l’uscita sotto il puntatore
output-zoom-to = in, out, reset o un fattore da 1 a 16
output-zoom-example-1 = ingrandisci della metà in più, attorno al puntatore
output-zoom-example-2 = ingrandisci tre volte
output-zoom-example-3 = mostra di nuovo tutto

## cast
output-cast = Mostra un’uscita nelle trasmissioni schermo dinamiche
output-cast-help = Una trasmissione schermo dinamica prosegue senza interruzioni quando viene puntata su altro.

## frames
output-frames = Conta i fotogrammi mostrati da ogni uscita

## brightness
output-brightness = Mostra o imposta la luminosità di un’uscita
output-brightness-help = Senza LEVEL la luminosità viene mostrata. Una modifica si ferma al livello più basso consentito dalla configurazione di lys-shell, e viene mostrato il livello raggiunto.
output-brightness-level = Il livello da 0 a 100, o un passo come +5 o -10
output-brightness-example-1 = porta l’uscita attiva al 50%
output-brightness-example-2 = aumentala di 10 punti
output-brightness-example-3 = abbassane un’altra di 10 punti

## resume-auto-brightness
output-resume-auto-brightness = Lascia che sia di nuovo la luce della stanza a regolare la luminosità
output-resume-auto-brightness-help = La luminosità automatica si mette in pausa quando la luminosità viene cambiata a mano.

## night-light
output-night-light = Mostra o imposta se le uscite mostrano colori più caldi di notte
output-night-light-help = Senza STATE viene mostrato, con la temperatura di colore mentre è attiva. Una pianificazione la riattiva o la disattiva al suo prossimo cambio.
output-night-light-state = Attivala, disattivala o passa dall’una all’altra
output-night-light-example-1 = attivala, o disattivala se è attiva

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Mostra una temperatura di colore per { $seconds } secondo
   *[other] Mostra una temperatura di colore per { $seconds } secondi
}
output-preview-night-light-help = Dopo, le uscite mostrano ciò che mostravano prima, la luce notturna se è attiva.
output-preview-night-light-kelvin = La temperatura di colore, da { $warmest }, la più calda, a { $coolest }
output-preview-night-light-example-1 = guarda quanto sono caldi 3000 kelvin
