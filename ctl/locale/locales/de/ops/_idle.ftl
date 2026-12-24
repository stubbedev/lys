### lysctl idle

idle-summary = Den Desktop wach halten, während niemand ihn benutzt
idle-service = die Leerlaufsperre
idle-forever = unbegrenzt
idle-until-off = bis es ausgeschaltet wird
idle-param-duration = Wie lange, etwa 90, 30m, 1h30m oder { $forever }; ohne Angabe die gespeicherte Dauer. Eine bloße Zahl gilt als Minuten
idle-label-kept-awake = Wach gehalten
idle-label-ends = Endet
idle-label-remaining = Verbleibend
idle-label-duration = Dauer
idle-label-apps = Apps
idle-label-reason = Grund
idle-error-length = { $value } ist weder eine Dauer wie 90, 30m oder 1h30m noch { $forever }

## status
idle-status = Anzeigen, ob der Desktop wach gehalten wird, wie lange und von welchen Apps

## on
idle-on = Den Desktop wach halten
idle-on-help = Die Bildschirme werden nicht gedimmt, die Sitzung wird nicht gesperrt und der Rechner geht nicht in den Ruhezustand, nur weil ihn niemand benutzt. Ist es bereits eingeschaltet, beginnt die Zeit neu.
idle-on-example-1 = anderthalb Stunden wach halten
idle-on-example-2 = wach halten, bis es ausgeschaltet wird

## off
idle-off = Den Desktop nicht mehr wach halten
idle-off-help = Eine App, die ihn wach hält, tut das weiterhin.

## toggle
idle-toggle = Den Desktop wach halten oder damit aufhören, wenn er bereits wach gehalten wird

## duration
idle-duration = Anzeigen oder festlegen, wie lange der Desktop standardmäßig wach gehalten wird
idle-duration-help = Ohne DURATION wird sie angezeigt. Wird sie geändert, während der Desktop wach gehalten wird, beginnt die Zeit neu.
idle-duration-duration = Die neue Dauer, etwa 90, 30m, 1h30m oder { $forever }; eine bloße Zahl gilt als Minuten
idle-duration-example-1 = ab jetzt 45 Minuten lang wach halten

## holds
idle-holds = Die Apps auflisten, die den Desktop wach halten, und warum
idle-holds-empty = Keine App hält den Desktop wach.

## watch
idle-watch = Anzeigen, was den Desktop gerade wach hält, und jedes Mal, wenn sich das ändert
