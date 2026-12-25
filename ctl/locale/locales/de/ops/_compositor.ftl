### lysctl compositor

compositor-summary = Der Compositor lys-wm: seine Konfiguration, seine Tastenbelegungen und seine Aktionen
compositor-none = keine
compositor-label-binary = Programmdatei
compositor-label-protocol = Protokoll
compositor-label-config-problems = Konfigurationsprobleme
compositor-label-submap = Submap
compositor-label-overview = Übersicht
compositor-label-reduced-motion = Reduzierte Bewegung
compositor-label-cast = Dynamische Bildschirmübertragung
compositor-label-problem = Problem
compositor-label-chord = Tastenkombination
compositor-label-action = Aktion
compositor-label-flags = Optionen
compositor-label-surface = Oberfläche
compositor-label-layer = Ebene
compositor-label-keyboard = Tastatur
compositor-label-upgraded = Aktualisiert
compositor-label-process = Prozess
compositor-label-clients = Clients
compositor-label-windows = Fenster
compositor-error-events-limited = die Ereignisse berichten von jedem Fenster, und einige davon dürfen nicht erreicht werden

## status
compositor-status = Den Zustand des Compositors anzeigen

## binary
compositor-binary = Den Pfad des lys-wm ausgeben, den die Sitzung ausführt

## reload
compositor-reload = Die Konfiguration neu einlesen und auflisten, was davon nicht übernommen wurde
compositor-reload-help = Eine Konfiguration, die sich nicht lesen lässt, wird abgelehnt, und die laufende bleibt bestehen.

## problems
compositor-problems = Auflisten, was beim letzten Laden der Konfiguration nicht übernommen wurde
compositor-problems-empty = Die Konfiguration ist vollständig übernommen.
compositor-problems-refused = Die Konfiguration wurde abgelehnt, die vorherige bleibt bestehen.

## dismiss-notice
compositor-dismiss-notice = Den Hinweis auf dem Bildschirm zur Konfiguration oder zu einer fehlgeschlagenen Aktualisierung ausblenden

## dispatch
compositor-dispatch = Aktionen über ihren Namen ausführen, wie eine Tastenbelegung es tut
compositor-dispatch-help = Jede ACTION ist eine Aktion mit ihren Argumenten, in Anführungszeichen. Sie laufen der Reihe nach und ohne Pause und brechen bei der ersten ab, die fehlschlägt. https://stubbedev.github.io/lys/wm/actions listet sie auf; die meisten haben einen eigenen Befehl unter window, workspace, output und input.
compositor-dispatch-action = Der Name einer Aktion, dann ihre Argumente
compositor-dispatch-example-1 = ein Terminal aus dem Compositor starten
compositor-dispatch-example-2 = eines auf Arbeitsfläche 3 starten
compositor-dispatch-example-3 = anzeigen, was jedes Bild neu zeichnet

## watch
compositor-watch = Ausgeben, was geschieht, bis lys-wm beendet wird
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc beschreibt die Ereignisse.
compositor-watch-event = Die auszugebenden Ereignisse; ohne Angabe alle
compositor-watch-snapshot = Zuerst die Ereignisse ausgeben, die den aktuellen Zustand aufbauen
compositor-watch-example-1 = jedes Ereignis ausgeben, ein JSON-Objekt pro Zeile
compositor-watch-example-2 = die Submap jetzt und bei jeder Änderung ausgeben

## binds
compositor-binds = Die Tastenbelegungen auflisten
compositor-binds-empty = Die Konfiguration belegt keine Taste.

## submap
compositor-submap = Die Submap ausgeben oder wählen, deren Tastenbelegungen gelten
compositor-submap-default = Die Standardbelegungen gelten.
compositor-submap-submap = Der Name der Submap, oder { $reset } für die Standardbelegungen
compositor-submap-example-1 = zu den Tastenbelegungen der Submap resize wechseln
compositor-submap-example-2 = zu den Standardbelegungen zurückkehren

## layers
compositor-layers = Die Leisten, Panels und Hintergrundbilder auflisten
compositor-layers-empty = Es gibt keine Layer-Oberflächen.

## overview
compositor-overview = Ausgeben, ob die Übersicht geöffnet ist, oder sie öffnen und schließen
compositor-overview-state = Öffnen, schließen oder zwischen beidem wechseln
compositor-overview-of = Die anzuzeigenden Fenster: die der Arbeitsfläche, der Ausgabe oder der fokussierten App
compositor-overview-example-1 = die Übersicht öffnen oder schließen
compositor-overview-example-2 = jedes Fenster der fokussierten App anzeigen

## show-desktop
compositor-show-desktop = Die Fenster beiseiteschieben, um den Desktop zu erreichen, oder zurück
compositor-show-desktop-state = Beiseiteschieben, zurück oder zum jeweils anderen
compositor-show-desktop-all = Auf jeder Ausgabe statt nur auf der unter dem Zeiger

## cast
compositor-cast = Ausgeben, was die dynamischen Bildschirmübertragungen zeigen
compositor-cast-help = Die cast-Befehle von window und output richten sie auf eines aus.
compositor-cast-window = Fenster { $window }
compositor-cast-output = Ausgabe { $output }
compositor-cast-nothing = nichts

## stop-cast
compositor-stop-cast = In den dynamischen Bildschirmübertragungen nichts zeigen

## upgrade
compositor-upgrade = Die Sitzung auf einen anderen lys-wm umziehen und ihre Fenster behalten
compositor-upgrade-help = Kann ein Client nicht behalten werden, wird es abgelehnt, und die Sitzung bleibt, wie sie war.
compositor-upgrade-binary = Der Pfad des neuen lys-wm
compositor-upgrade-notice = Eine Ablehnung oder einen Fehler auf jeder Ausgabe anzeigen, bis er geschlossen wird
compositor-upgrade-example-1 = zum installierten lys-wm umziehen
compositor-upgrade-unchanged = nein, diese Datei läuft bereits

## exit
compositor-exit = Die Sitzung beenden
compositor-exit-confirm = Die Sitzung beenden und alle Fenster schließen?
