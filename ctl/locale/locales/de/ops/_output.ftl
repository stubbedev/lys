### lysctl output

output-summary = Die Ausgaben: ihr Fokus, ihre Stromversorgung, ihr Licht und was sie zeigen
output-service-brightness = der Helligkeitsdienst
output-service-auto-brightness = die automatische Helligkeit
output-service-night-light = das Nachtlicht
output-empty = Es gibt keine Ausgaben.
output-until-reload = Das gilt, bis lys-wm seine Konfiguration neu einliest.
output-when-enabled = Eine deaktivierte Ausgabe übernimmt es, sobald sie aktiviert wird.
output-param-name = Der Name der Ausgabe
output-param-or-focused = Der Name der Ausgabe; ohne Angabe die fokussierte
output-param-or-all = Der Name der Ausgabe; ohne Angabe alle
output-param-toward = Die Ausgabe: { ctl-toward-output }
output-label-mode = Modus
output-label-scale = Skalierung
output-label-position = Position
output-label-rotation = Drehung
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Shader-Fehler
output-label-frames = Bilder
output-is-primary = primär
output-mirrors = spiegelt { $output }
output-disabled = deaktiviert
output-preferred = bevorzugt
output-not-supported = nicht unterstützt
output-error-scale = { $value } ist keine Skalierung über 0
output-error-zoom = { $value } ist weder in, out, reset noch ein Faktor
output-error-not-dimmable = keine dimmbare Ausgabe heißt { $name }
output-error-focus-unknown = es ist nicht bekannt, welche Ausgabe den Fokus hat; nennen Sie eine

## list
output-list = Die Ausgaben auflisten und die fokussierte markieren

## show
output-show = Eine Ausgabe anzeigen

## focus
output-focus = Eine Ausgabe fokussieren und das dort fokussierte Fenster

## power
output-power = Die Ausgaben ein- oder ausschalten
output-power-help = Eine ausgeschaltete Ausgabe behält ihre Fenster, und nur dieser Befehl schaltet sie wieder ein.
output-power-state = Einschalten, ausschalten oder zum jeweils anderen wechseln
output-power-example-1 = alle Ausgaben ausschalten
output-power-example-2 = eine ausschalten oder wieder einschalten

## modes
output-modes = Die Modi auflisten, die die Ausgaben zeigen können, und die aktuellen markieren
output-modes-help = Auch deaktivierte Ausgaben werden aufgelistet.

## mode
output-mode = Größe und Bildwiederholrate einer Ausgabe festlegen
output-mode-help = modes listet auf, was eine Ausgabe zeigen kann. { output-when-enabled } { output-until-reload }
output-mode-mode = Ihre Größe in Pixeln und nach einem @ ihre Bildwiederholrate in Hertz; ohne Angabe die schnellste
output-mode-example-1 = diese Größe mit 144 Hertz zeigen
output-mode-example-2 = diese Größe so schnell zeigen, wie die Ausgabe es kann

## scale
output-scale = Festlegen, wie groß eine Ausgabe zeichnet
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Das Wievielfache der Größe ihrer Pixel, von 0.25 bis 10
output-scale-example-1 = anderthalbmal so groß zeichnen

## rotate
output-rotate = Drehen oder spiegeln, was eine Ausgabe zeigt
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = Wie weit sie gegen den Uhrzeigersinn gedreht ist, in Grad; bei einer gespiegelten nach dem Spiegeln von links nach rechts
output-rotate-example-1 = es auf einem hochkant stehenden Monitor zeigen

## enable
output-enable = Eine deaktivierte Ausgabe zurück ins Layout holen

## disable
output-disable = Eine Ausgabe aus dem Layout nehmen
output-disable-help = Ihre Arbeitsflächen ziehen auf eine andere Ausgabe um, was power off nicht tut. Die letzte Ausgabe, die den Desktop zeigt, bleibt. { output-until-reload }

## primary
output-primary = Eine Ausgabe zur primären machen

## clear-primary
output-clear-primary = Keine Ausgabe als primär festlegen

## mirror
output-mirror = Eine Ausgabe zeigen lassen, was eine andere zeigt
output-mirror-shown = Der Name der Ausgabe, die sie zeigt
output-mirror-example-1 = den Bildschirm des Laptops auf dem Projektor zeigen

## unmirror
output-unmirror = Einer Ausgabe, die eine andere spiegelt, wieder eigene Arbeitsflächen geben

## create
output-create = Eine virtuelle Ausgabe hinzufügen und ihren Namen ausgeben
output-create-mode = Ihre Größe in Pixeln und nach einem @ ihre Bildwiederholrate in Hertz, falls nicht 60
output-create-name = Ihr Name; ohne Angabe wählt lys-wm einen
output-create-scale = Ihre Skalierung; ohne Angabe die der Konfiguration
output-create-example-1 = eine Ausgabe zum Teilen oder Streamen hinzufügen
output-create-example-2 = eine für ein Tablet hinzufügen

## remove
output-remove = Eine virtuelle Ausgabe entfernen
output-remove-help = Ihre Arbeitsflächen ziehen auf eine andere Ausgabe um, wie wenn ein Kabel gezogen wird.

## zoom
output-zoom = Die Ausgabe unter dem Zeiger vergrößern
output-zoom-to = in, out, reset oder ein Faktor von 1 bis 16
output-zoom-example-1 = um die Hälfte stärker vergrößern, um den Zeiger herum
output-zoom-example-2 = dreifach vergrößern
output-zoom-example-3 = wieder alles zeigen

## cast
output-cast = Eine Ausgabe in den dynamischen Bildschirmübertragungen zeigen
output-cast-help = Eine dynamische Bildschirmübertragung läuft ohne Unterbrechung weiter, wenn sie auf etwas anderes gerichtet wird.

## frames
output-frames = Die Bilder zählen, die jede Ausgabe gezeigt hat

## brightness
output-brightness = Ausgeben oder festlegen, wie hell eine Ausgabe ist
output-brightness-help = Ohne LEVEL wird die Helligkeit ausgegeben. Eine Änderung hält bei der niedrigsten Stufe an, die die Konfiguration von lys-shell zulässt, und die erreichte Stufe wird ausgegeben.
output-brightness-level = Die Stufe von 0 bis 100 oder ein Schritt wie +5 oder -10
output-brightness-example-1 = die fokussierte Ausgabe auf 50% setzen
output-brightness-example-2 = sie um 10 Punkte erhöhen
output-brightness-example-3 = eine andere um 10 Punkte verringern

## resume-auto-brightness
output-resume-auto-brightness = Die Helligkeit wieder vom Licht im Raum bestimmen lassen
output-resume-auto-brightness-help = Die automatische Helligkeit pausiert, wenn die Helligkeit von Hand geändert wird.

## night-light
output-night-light = Ausgeben oder festlegen, ob die Ausgaben nachts wärmere Farben zeigen
output-night-light-help = Ohne STATE wird es ausgegeben, solange es an ist mit der Farbtemperatur. Ein Zeitplan schaltet es bei seinem nächsten Wechsel wieder ein oder aus.
output-night-light-state = Ein- oder ausschalten oder zwischen beidem wechseln
output-night-light-example-1 = es einschalten, oder ausschalten, wenn es an ist

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Eine Farbtemperatur { $seconds } Sekunde lang zeigen
   *[other] Eine Farbtemperatur { $seconds } Sekunden lang zeigen
}
output-preview-night-light-help = Danach zeigen die Ausgaben wieder, was sie vorher zeigten, das Nachtlicht, wenn es an ist.
output-preview-night-light-kelvin = Die Farbtemperatur, von { $warmest }, der wärmsten, bis { $coolest }
output-preview-night-light-example-1 = sehen, wie warm 3000 Kelvin sind
