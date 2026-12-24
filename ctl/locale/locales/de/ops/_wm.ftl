### lysctl wm

wm-summary = Der Compositor lys-wm: seine Konfiguration, seine Tastenbelegungen und seine Aktionen
wm-none = keine
wm-label-binary = Programmdatei
wm-label-protocol = Protokoll
wm-label-config-problems = Konfigurationsprobleme
wm-label-submap = Submap
wm-label-overview = Übersicht
wm-label-reduced-motion = Reduzierte Bewegung
wm-label-cast = Dynamische Bildschirmübertragung
wm-label-problem = Problem
wm-label-chord = Tastenkombination
wm-label-action = Aktion
wm-label-flags = Optionen
wm-label-surface = Oberfläche
wm-label-layer = Ebene
wm-label-keyboard = Tastatur
wm-label-upgraded = Aktualisiert
wm-label-process = Prozess
wm-label-clients = Clients
wm-label-windows = Fenster
wm-error-events-limited = die Ereignisse berichten von jedem Fenster, und einige davon dürfen nicht erreicht werden

## status
wm-status = Den Zustand des Compositors anzeigen

## binary
wm-binary = Den Pfad des lys-wm ausgeben, den die Sitzung ausführt

## reload
wm-reload = Die Konfiguration neu einlesen und auflisten, was davon nicht übernommen wurde
wm-reload-help = Eine Konfiguration, die sich nicht lesen lässt, wird abgelehnt, und die laufende bleibt bestehen.

## problems
wm-problems = Auflisten, was beim letzten Laden der Konfiguration nicht übernommen wurde
wm-problems-empty = Die Konfiguration ist vollständig übernommen.
wm-problems-refused = Die Konfiguration wurde abgelehnt, die vorherige bleibt bestehen.

## dismiss-notice
wm-dismiss-notice = Den Hinweis auf dem Bildschirm zur Konfiguration oder zu einer fehlgeschlagenen Aktualisierung ausblenden

## dispatch
wm-dispatch = Aktionen über ihren Namen ausführen, wie eine Tastenbelegung es tut
wm-dispatch-help = Jede ACTION ist eine Aktion mit ihren Argumenten, in Anführungszeichen. Sie laufen der Reihe nach und ohne Pause und brechen bei der ersten ab, die fehlschlägt. https://stubbedev.github.io/lys/wm/actions listet sie auf; die meisten haben einen eigenen Befehl unter window, workspace, output und input.
wm-dispatch-action = Der Name einer Aktion, dann ihre Argumente
wm-dispatch-example-1 = ein Terminal aus dem Compositor starten
wm-dispatch-example-2 = eines auf Arbeitsfläche 3 starten
wm-dispatch-example-3 = anzeigen, was jedes Bild neu zeichnet

## watch
wm-watch = Ausgeben, was geschieht, bis lys-wm beendet wird
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc beschreibt die Ereignisse.
wm-watch-event = Die auszugebenden Ereignisse; ohne Angabe alle
wm-watch-snapshot = Zuerst die Ereignisse ausgeben, die den aktuellen Zustand aufbauen
wm-watch-example-1 = jedes Ereignis ausgeben, ein JSON-Objekt pro Zeile
wm-watch-example-2 = die Submap jetzt und bei jeder Änderung ausgeben

## binds
wm-binds = Die Tastenbelegungen auflisten
wm-binds-empty = Die Konfiguration belegt keine Taste.

## submap
wm-submap = Die Submap ausgeben oder wählen, deren Tastenbelegungen gelten
wm-submap-default = Die Standardbelegungen gelten.
wm-submap-submap = Der Name der Submap, oder { $reset } für die Standardbelegungen
wm-submap-example-1 = zu den Tastenbelegungen der Submap resize wechseln
wm-submap-example-2 = zu den Standardbelegungen zurückkehren

## layers
wm-layers = Die Leisten, Panels und Hintergrundbilder auflisten
wm-layers-empty = Es gibt keine Layer-Oberflächen.

## overview
wm-overview = Ausgeben, ob die Übersicht geöffnet ist, oder sie öffnen und schließen
wm-overview-state = Öffnen, schließen oder zwischen beidem wechseln
wm-overview-of = Die anzuzeigenden Fenster: die der Arbeitsfläche, der Ausgabe oder der fokussierten App
wm-overview-example-1 = die Übersicht öffnen oder schließen
wm-overview-example-2 = jedes Fenster der fokussierten App anzeigen

## show-desktop
wm-show-desktop = Die Fenster beiseiteschieben, um den Desktop zu erreichen, oder zurück
wm-show-desktop-state = Beiseiteschieben, zurück oder zum jeweils anderen
wm-show-desktop-all = Auf jeder Ausgabe statt nur auf der unter dem Zeiger

## cast
wm-cast = Ausgeben, was die dynamischen Bildschirmübertragungen zeigen
wm-cast-help = Die cast-Befehle von window und output richten sie auf eines aus.
wm-cast-window = Fenster { $window }
wm-cast-output = Ausgabe { $output }
wm-cast-nothing = nichts

## stop-cast
wm-stop-cast = In den dynamischen Bildschirmübertragungen nichts zeigen

## upgrade
wm-upgrade = Die Sitzung auf einen anderen lys-wm umziehen und ihre Fenster behalten
wm-upgrade-help = Kann ein Client nicht behalten werden, wird es abgelehnt, und die Sitzung bleibt, wie sie war.
wm-upgrade-binary = Der Pfad des neuen lys-wm
wm-upgrade-notice = Eine Ablehnung oder einen Fehler auf jeder Ausgabe anzeigen, bis er geschlossen wird
wm-upgrade-example-1 = zum installierten lys-wm umziehen
wm-upgrade-unchanged = nein, diese Datei läuft bereits

## exit
wm-exit = Die Sitzung beenden
wm-exit-confirm = Die Sitzung beenden und alle Fenster schließen?
