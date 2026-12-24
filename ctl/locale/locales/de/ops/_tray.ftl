### lysctl tray

tray-summary = Die Elemente, die Apps in den Infobereich legen, und ihre Menüs
tray-service = der Infobereich
tray-gone = entfernt
tray-label-menu = Menü
tray-label-entry = Eintrag
tray-label-enabled = Verfügbar
tray-param-item = Die ID oder der Titel eines Elements, wie list sie anzeigt
tray-error-no-item = kein Element im Infobereich heißt { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } Elemente im Infobereich heißen { $name }; nennen Sie eines davon über seine ID
    }
tray-error-no-choice = kein Eintrag heißt { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } Einträge heißen { $name }; nennen Sie einen davon über seine ID
    }

## list
tray-list = Die Elemente im Infobereich auflisten
tray-list-help = Ein Element ist { $active }, { $passive }, wenn seine App nichts mitzuteilen hat, oder { $attention }, wenn es Aufmerksamkeit verlangt.
tray-list-empty = Der Infobereich ist leer.

## activate
tray-activate = Das tun, was ein Klick auf ein Element tut
tray-activate-help = Was das ist, entscheidet seine App. Ein Element, das nur ein Menü hat, lässt sich nicht aktivieren.

## menu
tray-menu = Auflisten, was im Menü eines Elements gewählt werden kann
tray-menu-help = Ein Eintrag eines Untermenüs wird nach den Namen der Untermenüs aufgeführt, in denen er liegt. Eine App kann ihre Einträge bei jedem Öffnen des Menüs neu nummerieren.
tray-menu-empty = Das Menü ist leer.

## choose
tray-choose = Einen Eintrag im Menü eines Elements wählen
tray-choose-entry = Die ID oder die Beschriftung eines Eintrags, wie menu sie anzeigt
tray-choose-example-1 = einen Eintrag über seine Beschriftung wählen

## watch
tray-watch = Jedes Element jetzt ausgeben und wann immer es erscheint, sich ändert oder verschwindet
