### lysctl window

window-summary = Die Fenster: ihr Fokus, ihr Platz und wie jedes angezeigt wird
window-param-window = Die ID des Fensters; ohne Angabe das fokussierte
window-param-id = Die ID des Fensters
window-param-scratchpad = Der Name des Scratchpads
window-param-workspace = Die Arbeitsfläche
window-state-unresponsive = reagiert nicht
window-state-urgent = dringend
window-state-floating = schwebend
window-state-fullscreen = Vollbild
window-state-maximized = maximiert
window-state-pinned = angeheftet
window-state-minimized = minimiert
window-state-swallowed = verschluckt
window-label-position = Position
window-label-process = Prozess
window-subject = Fenster { $window } von { $app }, { $title }
window-error-no-window = kein Fenster { $window }
window-error-not-target = { $value } ist weder die ID eines Fensters noch ein Ziel
window-state-help = Ohne STATE wird der Zustand ausgegeben.
window-state-state = Einschalten, ausschalten oder zwischen beidem wechseln
window-on-scrolling = Das gilt für eine scrollende Arbeitsfläche.

## list
window-list = Die Fenster auflisten, die ältesten zuerst, und das fokussierte markieren
window-list-empty = Es gibt keine Fenster.

## show
window-show = Ein Fenster anzeigen

## pick
window-pick = Auf einen Klick auf ein Fenster warten und seine ID ausgeben
window-pick-help = Escape bricht ab.

## icon
window-icon = Das Symbol, das sich ein Fenster gegeben hat, als PNG ausgeben
window-icon-example-1 = das Symbol von Fenster 7 speichern
window-icon-size = Die gewünschte Kantenlänge in Pixeln: Das Bild, das ihr am nächsten kommt, wird ausgegeben

## focus
window-focus = Ein Fenster fokussieren
window-focus-help = Ein Fenster auf einer anderen Arbeitsfläche wird dort gezeigt, ein minimiertes kehrt zurück. Statt einer ID ist WINDOW left, right, up oder down, last für das zuvor fokussierte Fenster, urgent für eines, das Aufmerksamkeit verlangt, floating oder tiled für die Fenster dieser Art auf der Arbeitsfläche, oder parent und child für die Gruppe um das fokussierte Fenster und zurück.
window-focus-example-1 = Fenster 7 fokussieren
window-focus-example-2 = das Fenster links fokussieren
window-focus-example-3 = zum zuvor fokussierten Fenster zurückkehren
window-focus-window = Die ID des Fensters oder wo es liegt
window-focus-left = das Fenster links
window-focus-right = das Fenster rechts
window-focus-up = das Fenster darüber
window-focus-down = das Fenster darunter
window-focus-last = das zuvor fokussierte Fenster
window-focus-urgent = das Fenster, das Aufmerksamkeit verlangt
window-focus-floating = die schwebenden Fenster
window-focus-tiled = die gekachelten Fenster
window-focus-parent = die Gruppe um das fokussierte Fenster
window-focus-child = zurück aus einer Gruppe hinunter

## close
window-close = Ein Fenster bitten, sich zu schließen

## minimize
window-minimize = Ein Fenster mit seinen Dialogen ausblenden

## restore
window-restore = Ein minimiertes Fenster zurückholen und fokussieren
window-restore-window = Die ID des Fensters; ohne Angabe das zuletzt minimierte

## summon
window-summon = Das Fenster einer App hierher holen und fokussieren oder die App starten
window-summon-example-1 = ein Terminal auf diese Arbeitsfläche holen oder eines öffnen
window-summon-app = Ein regulärer Ausdruck ohne Leerzeichen, auf den die App-ID passt
window-summon-command = Der Shell-Befehl, der ausgeführt wird, wenn es kein solches Fenster gibt

## float
window-float = Ausgeben oder festlegen, ob ein Fenster schwebt

## fullscreen
window-fullscreen = Ausgeben oder festlegen, ob ein Fenster seine Ausgabe bedeckt
window-fullscreen-example-1 = das Fenster in den Vollbildmodus schalten oder ihn beenden
window-fullscreen-example-2 = einen Videoplayer seine Kachel füllen lassen
window-fullscreen-fake = Das Fenster lassen, wo es ist, und ihm nur mitteilen, dass es im Vollbild ist

## maximize
window-maximize = Ausgeben oder festlegen, ob ein Fenster den nutzbaren Bereich füllt
window-maximize-help = { window-state-help } Ein maximiertes Fenster lässt die Leisten sichtbar.

## pin
window-pin = Ausgeben oder festlegen, ob ein Fenster auf jeder Arbeitsfläche bleibt
window-pin-help = { window-state-help } Ein gekacheltes Fenster wird zuerst schwebend.

## swallow
window-swallow = Ausgeben oder festlegen, ob ein Fenster sein Terminal verbirgt
window-swallow-help = { window-state-help } Es ist eingeschaltet für ein Fenster, das anstelle des Terminals gezeigt wird, aus dem es gestartet wurde.

## move
window-move = Ein Fenster verschieben
window-move-help = Am Rand seiner Arbeitsfläche wechselt das Fenster auf die benachbarte Ausgabe. Out hebt es aus seiner Gruppe heraus.
window-move-way = In welche Richtung, oder aus seiner Gruppe heraus

## swap
window-swap = Ein Fenster mit seinem Nachbarn tauschen
window-swap-help = Jeder Platz behält seine Größe.
window-swap-direction = In welche Richtung

## resize
window-resize = Ein Fenster vergrößern oder verkleinern
window-resize-example-1 = es 40 Pixel breiter und 20 niedriger machen
window-resize-width = Die Pixel, die zur Breite hinzukommen
window-resize-height = Die Pixel, die zur Höhe hinzukommen

## place
window-place = Ein Fenster schwebend auf einen Teil des Bildschirms legen
window-place-help = Restore bringt das Fenster dorthin zurück, wo es vorher war, schwebend oder gekachelt.
window-place-position = Der Teil des nutzbaren Bereichs

## move-to-workspace
window-move-to-workspace = Ein Fenster auf eine Arbeitsfläche verschieben
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = das Fenster auf Arbeitsfläche 3 schicken
window-move-to-workspace-example-2 = es auf eine neue Arbeitsfläche mitnehmen
window-move-to-workspace-follow = Diese Arbeitsfläche zeigen, mit dem Fenster im Fokus

## move-to-output
window-move-to-output = Ein Fenster auf eine Ausgabe verschieben und dort fokussieren
window-move-to-output-output = Die Ausgabe: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Ein Fenster in ein Scratchpad verschieben

## group
window-group = Ein Fenster in eine neue Gruppe einschließen
window-group-layout = Wie die Gruppe ihre Fenster anordnet
window-group-ephemeral = Die Gruppe auflösen, wenn nur ein Fenster übrig ist

## regroup
window-regroup = Die Anordnung der Gruppe eines Fensters ändern
window-regroup-help = Toggle-tabs wechselt zwischen Tabs und der Teilung davor, opposite zwischen den beiden Teilungen.
window-regroup-layout = Die neue Anordnung

## tab
window-tab = Einen Tab der nächsten Tab-Gruppe um das fokussierte Fenster zeigen
window-tab-tab = Die Nummer des Tabs ab 1, next oder prev
window-tab-wrap = Nach dem letzten Tab am anderen Ende weitermachen

## lock-tabs
window-lock-tabs = Neue Fenster aus der nächsten Tab-Gruppe um ein Fenster heraushalten
window-lock-tabs-state = Die Gruppe sperren, entsperren oder zwischen beidem wechseln

## equalize
window-equalize = Den Fenstern der Gruppe eines Fensters gleich viel Platz geben
window-equalize-all = Das für jede Gruppe der Arbeitsfläche tun

## consume
window-consume = Ein Fenster in die Spalte daneben verschieben
window-consume-help = { window-on-scrolling }
window-consume-side = Die Seite, auf der die Spalte liegt

## expel
window-expel = Ein Fenster in eine eigene Spalte herausnehmen
window-expel-help = { window-on-scrolling }

## center
window-center = Die Spalte eines Fensters in die Mitte der Ausgabe scrollen
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Die Breite der Spalte eines Fensters festlegen
window-column-width-help = WIDTH ist ein Anteil an der Ausgabe wie 50%, Pixel wie 800px, beides mit + oder -, um sie um so viel zu ändern, oder next und prev für die Voreinstellungen der Konfiguration. { window-on-scrolling }
window-column-width-example-1 = die halbe Ausgabe einnehmen
window-column-width-example-2 = ein Zehntel mehr davon einnehmen
window-column-width-example-3 = zur nächsten Voreinstellung gehen
window-column-width-width = Die Breite oder die Änderung

## column-layout
window-column-layout = Die Fenster der Spalte eines Fensters gestapelt oder als Tabs zeigen
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = Wie sie gezeigt werden

## set
window-set = Einem Fenster eine eigene Regel geben, bis es sich schließt
window-set-help = KEY und VALUE sind die einer Fensterregel in der Konfiguration von lys-wm und haben Vorrang vor jeder Regel dort.
window-set-example-1 = Fenster 7 durchscheinen lassen
window-set-example-2 = ihm einen roten Rahmen geben
window-set-key = Der Schlüssel der Regel
window-set-value = Ihr Wert, wie in der Konfigurationsdatei

## cast
window-cast = Ein Fenster in den dynamischen Bildschirmübertragungen zeigen
window-cast-help = Eine dynamische Bildschirmübertragung läuft ohne Unterbrechung weiter, wenn sie auf etwas anderes gerichtet wird.
