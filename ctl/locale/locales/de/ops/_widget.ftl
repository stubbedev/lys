### lysctl widget

widget-summary = Die eigenen Widgets der Leiste und Einblendungen
widget-label-label = Beschriftung
widget-error-label-or-preset = geben Sie eine Beschriftung oder eine Vorlage an
widget-error-percentage = der Prozentwert { $percentage } liegt nicht zwischen 0 und 100
widget-error-duration = die Dauer { $duration } liegt nicht zwischen { $shortest } und { $longest }

## list
widget-list = Die eigenen Widgets nach ihrer ID auflisten
widget-list-empty = Die Einstellungen haben kein eigenes Widget.

## update
widget-update = Einem eigenen Widget einen Text zum Anzeigen geben
widget-update-help = Er wird gelesen wie die Ausgabe des eigenen Befehls des Widgets: ein einfacher Text oder JSON mit text, alt, percentage, class und tooltip.
widget-update-example-1 = einen Text zeigen
widget-update-example-2 = ihm auch eine Klasse für den Stil geben
widget-update-example-3 = zeigen, was ein anderer Befehl in diesen schreibt
widget-update-widget = Die ID des Widgets, wie list sie zeigt
widget-update-text = Was gezeigt wird

## list-presets
widget-list-presets = Die Einblendungen der Einstellungen auflisten, von denen toast ausgehen kann
widget-list-presets-empty = Die Einstellungen haben keine Einblendungsvorlage.

## toast
widget-toast = Kurz eine Meldung auf dem Bildschirm zeigen
widget-toast-help = Eine Vorlage aus osd.presets liefert die ausgelassene Beschriftung und das Symbol. Ein leeres LABEL zeigt nur ein Symbol.
widget-toast-example-1 = einen Text und ein Symbol zeigen
widget-toast-example-2 = einen Pegel zeigen
widget-toast-example-3 = eine Vorlage fünf Sekunden lang zeigen
widget-toast-label = Was sie sagt; ohne Vorlage nötig
widget-toast-preset = Die ID der Vorlage, von der ausgegangen wird, wie list-presets sie zeigt
widget-toast-icon = Der Name eines Symbols
widget-toast-class = Eine Klasse, über die ein eigener Stil sie auswählt
widget-toast-percentage = Der Pegel eines Balkens, von 0 bis 100
widget-toast-duration = Wie lange sie zu sehen ist, statt der Zeit aus den Einstellungen
