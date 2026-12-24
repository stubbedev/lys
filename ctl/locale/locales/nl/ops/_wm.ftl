### lysctl wm

wm-summary = De compositor lys-wm: de configuratie, de sneltoetsen en de acties
wm-none = geen
wm-label-binary = Programma
wm-label-protocol = Protocol
wm-label-config-problems = Configuratieproblemen
wm-label-submap = Submap
wm-label-overview = Overzicht
wm-label-reduced-motion = Minder beweging
wm-label-cast = Dynamische schermdeling
wm-label-problem = Probleem
wm-label-chord = Toetscombinatie
wm-label-action = Actie
wm-label-flags = Opties
wm-label-surface = Oppervlak
wm-label-layer = Laag
wm-label-keyboard = Toetsenbord
wm-label-upgraded = Bijgewerkt
wm-label-process = Proces
wm-label-clients = Clients
wm-label-windows = Vensters
wm-error-events-limited = de gebeurtenissen vertellen over elk venster, en sommige mogen niet bereikt worden

## status
wm-status = De toestand van de compositor tonen

## binary
wm-binary = Het pad tonen van de lys-wm die de sessie draait

## reload
wm-reload = De configuratie opnieuw inlezen en tonen wat er niet van is toegepast
wm-reload-help = Een configuratie die niet te lezen is, wordt geweigerd, en de huidige blijft.

## problems
wm-problems = Tonen wat de laatste keer laden van de configuratie niet heeft toegepast
wm-problems-empty = De configuratie is volledig toegepast.
wm-problems-refused = De configuratie is geweigerd, en de vorige blijft.

## dismiss-notice
wm-dismiss-notice = De melding op het scherm over de configuratie of een mislukte update verbergen

## dispatch
wm-dispatch = Acties bij hun naam uitvoeren, zoals een sneltoets dat doet
wm-dispatch-help = Elke ACTION is één actie met haar argumenten, tussen aanhalingstekens. Ze worden op volgorde en in één keer uitgevoerd, en stoppen bij de eerste die mislukt. https://stubbedev.github.io/lys/wm/actions somt ze op; de meeste hebben een eigen opdracht onder window, workspace, output en input.
wm-dispatch-action = De naam van een actie, gevolgd door haar argumenten
wm-dispatch-example-1 = een terminal starten vanuit de compositor
wm-dispatch-example-2 = er een starten op werkblad 3
wm-dispatch-example-3 = tonen wat elk beeld opnieuw tekent

## watch
wm-watch = Tonen wat er gebeurt totdat lys-wm stopt
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc beschrijft de gebeurtenissen.
wm-watch-event = De te tonen gebeurtenissen; weggelaten alle
wm-watch-snapshot = Eerst de gebeurtenissen tonen die de huidige toestand opbouwen
wm-watch-example-1 = elke gebeurtenis tonen, één JSON-object per regel
wm-watch-example-2 = de submap nu tonen en telkens als die verandert

## binds
wm-binds = De sneltoetsen tonen
wm-binds-empty = De configuratie wijst geen enkele toets toe.

## submap
wm-submap = De submap tonen of kiezen waarvan de sneltoetsen gelden
wm-submap-default = De standaardsneltoetsen gelden.
wm-submap-submap = De naam van de submap, of { $reset } voor de standaardsneltoetsen
wm-submap-example-1 = overschakelen naar de sneltoetsen van de submap resize
wm-submap-example-2 = terug naar de standaardsneltoetsen

## layers
wm-layers = De balken, panelen en achtergronden tonen
wm-layers-empty = Er zijn geen laagoppervlakken.

## overview
wm-overview = Tonen of het overzicht open is, of het openen en sluiten
wm-overview-state = Openen, sluiten of wisselen tussen beide
wm-overview-of = De te tonen vensters: die van het werkblad, de uitvoer of de app met focus
wm-overview-example-1 = het overzicht openen, of sluiten
wm-overview-example-2 = elk venster van de app met focus tonen

## show-desktop
wm-show-desktop = De vensters opzij schuiven om bij het bureaublad te komen, of terug
wm-show-desktop-state = Opzij schuiven, terugzetten of wisselen tussen beide
wm-show-desktop-all = Op elke uitvoer in plaats van die onder de aanwijzer

## cast
wm-cast = Tonen wat de dynamische schermdelingen laten zien
wm-cast-help = De cast-opdrachten van window en output richten ze op één ervan.
wm-cast-window = venster { $window }
wm-cast-output = uitvoer { $output }
wm-cast-nothing = niets

## stop-cast
wm-stop-cast = Niets tonen in de dynamische schermdelingen

## upgrade
wm-upgrade = De sessie overzetten naar een andere lys-wm en de vensters behouden
wm-upgrade-help = Het wordt geweigerd, en de sessie blijft zoals ze was, als een client niet behouden kan worden.
wm-upgrade-binary = Het pad van de nieuwe lys-wm
wm-upgrade-notice = Een weigering of fout op elke uitvoer tonen totdat die wordt weggeklikt
wm-upgrade-example-1 = overzetten naar de geïnstalleerde lys-wm
wm-upgrade-unchanged = nee, dat bestand draait al

## exit
wm-exit = De sessie beëindigen
wm-exit-confirm = De sessie beëindigen en alle vensters sluiten?
