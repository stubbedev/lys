### lysctl compositor

compositor-summary = De compositor lys-wm: de configuratie, de sneltoetsen en de acties
compositor-none = geen
compositor-label-binary = Programma
compositor-label-protocol = Protocol
compositor-label-config-problems = Configuratieproblemen
compositor-label-submap = Submap
compositor-label-overview = Overzicht
compositor-label-reduced-motion = Minder beweging
compositor-label-cast = Dynamische schermdeling
compositor-label-problem = Probleem
compositor-label-chord = Toetscombinatie
compositor-label-action = Actie
compositor-label-flags = Opties
compositor-label-surface = Oppervlak
compositor-label-layer = Laag
compositor-label-keyboard = Toetsenbord
compositor-label-upgraded = Bijgewerkt
compositor-label-process = Proces
compositor-label-clients = Clients
compositor-label-windows = Vensters
compositor-error-events-limited = de gebeurtenissen vertellen over elk venster, en sommige mogen niet bereikt worden

## status
compositor-status = De toestand van de compositor tonen

## binary
compositor-binary = Het pad tonen van de lys-wm die de sessie draait

## reload
compositor-reload = De configuratie opnieuw inlezen en tonen wat er niet van is toegepast
compositor-reload-help = Een configuratie die niet te lezen is, wordt geweigerd, en de huidige blijft.

## problems
compositor-problems = Tonen wat de laatste keer laden van de configuratie niet heeft toegepast
compositor-problems-empty = De configuratie is volledig toegepast.
compositor-problems-refused = De configuratie is geweigerd, en de vorige blijft.

## dismiss-notice
compositor-dismiss-notice = De melding op het scherm over de configuratie of een mislukte update verbergen

## dispatch
compositor-dispatch = Acties bij hun naam uitvoeren, zoals een sneltoets dat doet
compositor-dispatch-help = Elke ACTION is één actie met haar argumenten, tussen aanhalingstekens. Ze worden op volgorde en in één keer uitgevoerd, en stoppen bij de eerste die mislukt. https://stubbedev.github.io/lys/wm/actions somt ze op; de meeste hebben een eigen opdracht onder window, workspace, output en input.
compositor-dispatch-action = De naam van een actie, gevolgd door haar argumenten
compositor-dispatch-example-1 = een terminal starten vanuit de compositor
compositor-dispatch-example-2 = er een starten op werkblad 3
compositor-dispatch-example-3 = tonen wat elk beeld opnieuw tekent

## watch
compositor-watch = Tonen wat er gebeurt totdat lys-wm stopt
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc beschrijft de gebeurtenissen.
compositor-watch-event = De te tonen gebeurtenissen; weggelaten alle
compositor-watch-snapshot = Eerst de gebeurtenissen tonen die de huidige toestand opbouwen
compositor-watch-example-1 = elke gebeurtenis tonen, één JSON-object per regel
compositor-watch-example-2 = de submap nu tonen en telkens als die verandert

## binds
compositor-binds = De sneltoetsen tonen
compositor-binds-empty = De configuratie wijst geen enkele toets toe.

## submap
compositor-submap = De submap tonen of kiezen waarvan de sneltoetsen gelden
compositor-submap-default = De standaardsneltoetsen gelden.
compositor-submap-submap = De naam van de submap, of { $reset } voor de standaardsneltoetsen
compositor-submap-example-1 = overschakelen naar de sneltoetsen van de submap resize
compositor-submap-example-2 = terug naar de standaardsneltoetsen

## layers
compositor-layers = De balken, panelen en achtergronden tonen
compositor-layers-empty = Er zijn geen laagoppervlakken.

## overview
compositor-overview = Tonen of het overzicht open is, of het openen en sluiten
compositor-overview-state = Openen, sluiten of wisselen tussen beide
compositor-overview-of = De te tonen vensters: die van het werkblad, de uitvoer of de app met focus
compositor-overview-example-1 = het overzicht openen, of sluiten
compositor-overview-example-2 = elk venster van de app met focus tonen

## show-desktop
compositor-show-desktop = De vensters opzij schuiven om bij het bureaublad te komen, of terug
compositor-show-desktop-state = Opzij schuiven, terugzetten of wisselen tussen beide
compositor-show-desktop-all = Op elke uitvoer in plaats van die onder de aanwijzer

## cast
compositor-cast = Tonen wat de dynamische schermdelingen laten zien
compositor-cast-help = De cast-opdrachten van window en output richten ze op één ervan.
compositor-cast-window = venster { $window }
compositor-cast-output = uitvoer { $output }
compositor-cast-nothing = niets

## stop-cast
compositor-stop-cast = Niets tonen in de dynamische schermdelingen

## upgrade
compositor-upgrade = De sessie overzetten naar een andere lys-wm en de vensters behouden
compositor-upgrade-help = Het wordt geweigerd, en de sessie blijft zoals ze was, als een client niet behouden kan worden.
compositor-upgrade-binary = Het pad van de nieuwe lys-wm
compositor-upgrade-notice = Een weigering of fout op elke uitvoer tonen totdat die wordt weggeklikt
compositor-upgrade-example-1 = overzetten naar de geïnstalleerde lys-wm
compositor-upgrade-unchanged = nee, dat bestand draait al

## exit
compositor-exit = De sessie beëindigen
compositor-exit-confirm = De sessie beëindigen en alle vensters sluiten?
