### lysctl window

window-summary = De vensters: hun focus, hun plaats en hoe elk wordt getoond
window-param-window = De ID van het venster; weggelaten het venster met de focus
window-param-id = De ID van het venster
window-param-scratchpad = De naam van het scratchpad
window-param-workspace = Het werkblad
window-state-unresponsive = reageert niet
window-state-urgent = dringend
window-state-floating = zwevend
window-state-fullscreen = schermvullend
window-state-maximized = gemaximaliseerd
window-state-pinned = vastgezet
window-state-minimized = geminimaliseerd
window-state-swallowed = opgeslokt
window-label-position = Positie
window-label-process = Proces
window-subject = venster { $window } van { $app }, { $title }
window-error-no-window = geen venster { $window }
window-error-not-target = { $value } is geen ID van een venster en ook geen bestemming
window-state-help = Zonder STATE wordt de toestand getoond.
window-state-state = Aanzetten, uitzetten of tussen beide wisselen
window-on-scrolling = Het is voor een scrollend werkblad.

## list
window-list = De vensters tonen, de oudste eerst, en het venster met de focus markeren
window-list-empty = Er zijn geen vensters.

## show
window-show = Een venster tonen

## pick
window-pick = Wachten op een klik op een venster en de ID ervan tonen
window-pick-help = Escape annuleert.

## icon
window-icon = Het pictogram dat een venster zichzelf gaf als PNG uitvoeren
window-icon-example-1 = het pictogram van venster 7 opslaan
window-icon-size = De gewenste zijde in pixels: de afbeelding die daar het dichtst bij ligt, wordt uitgevoerd

## focus
window-focus = Een venster de focus geven
window-focus-help = Een venster op een ander werkblad wordt daar getoond, en een geminimaliseerd venster komt terug. Behalve een ID is WINDOW left, right, up of down, last voor het venster dat eerder de focus had, urgent voor een venster dat aandacht vraagt, floating of tiled voor de vensters van die soort op het werkblad, of parent en child voor de groep rond het venster met de focus en terug.
window-focus-example-1 = venster 7 de focus geven
window-focus-example-2 = het venster links de focus geven
window-focus-example-3 = teruggaan naar het venster dat eerder de focus had
window-focus-window = De ID van het venster, of waar het is
window-focus-left = het venster links
window-focus-right = het venster rechts
window-focus-up = het venster erboven
window-focus-down = het venster eronder
window-focus-last = het venster dat eerder de focus had
window-focus-urgent = het venster dat aandacht vraagt
window-focus-floating = de zwevende vensters
window-focus-tiled = de getegelde vensters
window-focus-parent = de groep rond het venster met de focus
window-focus-child = terug omlaag uit een groep

## close
window-close = Een venster vragen te sluiten

## minimize
window-minimize = Een venster met zijn dialoogvensters verbergen

## restore
window-restore = Een geminimaliseerd venster terughalen en de focus geven
window-restore-window = De ID van het venster; weggelaten het laatst geminimaliseerde

## summon
window-summon = Het venster van een app hierheen halen en de focus geven, of de app starten
window-summon-example-1 = een terminal naar dit werkblad halen, of er een openen
window-summon-app = Een reguliere expressie zonder spaties waar de app-ID aan voldoet
window-summon-command = De shellopdracht die wordt uitgevoerd als er geen zo’n venster is

## float
window-float = Tonen of instellen of een venster zweeft

## fullscreen
window-fullscreen = Tonen of instellen of een venster zijn uitvoer bedekt
window-fullscreen-example-1 = het venster schermvullend maken, of dat beëindigen
window-fullscreen-example-2 = een videospeler zijn tegel laten vullen
window-fullscreen-fake = Het venster laten waar het is en het alleen vertellen dat het schermvullend is

## maximize
window-maximize = Tonen of instellen of een venster het bruikbare gebied vult
window-maximize-help = { window-state-help } Een gemaximaliseerd venster laat de balken in beeld.

## pin
window-pin = Tonen of instellen of een venster op elk werkblad blijft
window-pin-help = { window-state-help } Een getegeld venster gaat eerst zweven.

## swallow
window-swallow = Tonen of instellen of een venster zijn terminal verbergt
window-swallow-help = { window-state-help } Het staat aan voor een venster dat wordt getoond in plaats van de terminal waaruit het is gestart.

## move
window-move = Een venster verplaatsen
window-move-help = Aan de rand van zijn werkblad gaat het venster over naar de naburige uitvoer. Out haalt het uit zijn groep.
window-move-way = Welke kant op, of uit zijn groep

## swap
window-swap = Een venster met zijn buur verwisselen
window-swap-help = Elke plaats houdt zijn grootte.
window-swap-direction = Welke kant op

## resize
window-resize = Een venster groter of kleiner maken
window-resize-example-1 = het 40 pixels breder en 20 lager maken
window-resize-width = De pixels die bij de breedte komen
window-resize-height = De pixels die bij de hoogte komen

## place
window-place = Een venster zwevend op een deel van het scherm leggen
window-place-help = Restore zet het venster terug waar het eerder was, zwevend of getegeld.
window-place-position = Het deel van het bruikbare gebied

## move-to-workspace
window-move-to-workspace = Een venster naar een werkblad verplaatsen
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = het venster naar werkblad 3 sturen
window-move-to-workspace-example-2 = het meenemen naar een nieuw werkblad
window-move-to-workspace-follow = Dat werkblad tonen, met de focus op het venster

## move-to-output
window-move-to-output = Een venster naar een uitvoer verplaatsen en het daar de focus geven
window-move-to-output-output = De uitvoer: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Een venster naar een scratchpad verplaatsen

## group
window-group = Een venster in een nieuwe groep plaatsen
window-group-layout = Hoe de groep zijn vensters schikt
window-group-ephemeral = De groep opheffen als er één venster over is

## regroup
window-regroup = De indeling van de groep van een venster wijzigen
window-regroup-help = Toggle-tabs wisselt tussen tabbladen en de splitsing ervoor, opposite tussen de twee splitsingen.
window-regroup-layout = De nieuwe indeling

## tab
window-tab = Een tabblad tonen van de dichtstbijzijnde tabbladgroep rond het venster met de focus
window-tab-tab = Het nummer van het tabblad vanaf 1, next of prev
window-tab-wrap = Na het laatste tabblad aan de andere kant verdergaan

## lock-tabs
window-lock-tabs = Nieuwe vensters buiten de dichtstbijzijnde tabbladgroep rond een venster houden
window-lock-tabs-state = De groep vergrendelen, ontgrendelen of tussen beide wisselen

## equalize
window-equalize = De vensters van de groep van een venster gelijke delen geven
window-equalize-all = Dat voor elke groep van het werkblad doen

## consume
window-consume = Een venster naar de kolom ernaast verplaatsen
window-consume-help = { window-on-scrolling }
window-consume-side = De kant waar de kolom is

## expel
window-expel = Een venster naar een eigen kolom halen
window-expel-help = { window-on-scrolling }

## center
window-center = De kolom van een venster naar het midden van de uitvoer scrollen
window-center-help = { window-on-scrolling }

## column-width
window-column-width = De breedte van de kolom van een venster instellen
window-column-width-help = WIDTH is een deel van de uitvoer zoals 50%, pixels zoals 800px, elk met + of - om het met zoveel te veranderen, of next en prev voor de voorinstellingen van de configuratie. { window-on-scrolling }
window-column-width-example-1 = de helft van de uitvoer innemen
window-column-width-example-2 = er een tiende meer van innemen
window-column-width-example-3 = naar de volgende voorinstelling gaan
window-column-width-width = De breedte, of de verandering

## column-layout
window-column-layout = De vensters van de kolom van een venster gestapeld of als tabbladen tonen
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = Hoe ze te tonen

## set
window-set = Een venster een eigen regel geven tot het sluit
window-set-help = KEY en VALUE zijn die van een vensterregel in de configuratie van lys-wm, en gaan voor elke regel daar.
window-set-example-1 = venster 7 laten doorschijnen
window-set-example-2 = het een rode rand geven
window-set-key = De sleutel van de regel
window-set-value = De waarde ervan, zoals in het configuratiebestand

## cast
window-cast = Een venster tonen in de dynamische schermuitzendingen
window-cast-help = Een dynamische schermuitzending gaat zonder onderbreking door wanneer die op iets anders wordt gericht.
