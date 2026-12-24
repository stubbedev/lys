### lysctl media

media-summary = Die Mediaplayer und was sie abspielen
media-service = der Mediendienst
media-param-player = Die ID oder der Name eines Players, wie list sie zeigt, statt des aktiven
media-no-player = kein Player
media-label-player = Player
media-label-artist = Interpret
media-label-album = Album
media-label-length = Länge
media-label-loop = Wiederholung
media-label-shuffle = Zufallswiedergabe
media-error-no-player = kein Player heißt { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } Player heißen { $name }; nennen Sie einen davon über seine ID
    }
media-error-not-position = { $value } ist weder eine Position wie 90 oder 1m30s noch ein Schritt wie +10 oder -10
media-error-no-shuffle = { $player } hat keine Zufallswiedergabe
media-error-no-loop = { $player } hat keinen Wiederholungsmodus
media-error-no-lyrics = lrclib.net hat keinen Liedtext zu { $title } von { $artist }

## list
media-list = Die Player auflisten und den aktiven markieren
media-list-empty = Es gibt keine Player.

## status
media-status = Einen Player zeigen und was er abspielt

## play, pause, toggle, stop, next, previous
media-play = Wiedergabe starten oder fortsetzen
media-pause = Anhalten
media-toggle = Einen spielenden Player anhalten, einen angehaltenen abspielen
media-stop = Wiedergabe beenden
media-next = Zum nächsten Titel springen
media-previous = Zum vorigen Titel zurückgehen

## position
media-position = Ausgeben oder festlegen, wie weit ein Player in seinem Titel ist
media-position-help = Ohne POSITION wird sie ausgegeben, mit der Länge des Titels, wenn der Player sie angibt. Ein Schritt endet am Anfang und am Ende des Titels.
media-position-position = Die Position, etwa 90 oder 1m30s, oder ein Schritt wie +10 oder -10; eine bloße Zahl gilt als Sekunden
media-position-example-1 = anderthalb Minuten in den Titel springen
media-position-example-2 = 10 Sekunden vorspringen
media-position-example-3 = 10 Sekunden zurückgehen

## shuffle
media-shuffle = Ausgeben oder festlegen, ob die Titel in zufälliger Reihenfolge spielen
media-shuffle-help = Ohne STATE wird es ausgegeben.
media-shuffle-state = Ein- oder ausschalten oder zwischen beidem umschalten
media-shuffle-example-1 = einschalten, oder ausschalten, wenn sie an ist

## loop
media-loop = Ausgeben oder festlegen, was ein Player wiederholt
media-loop-help = Ohne MODE wird es ausgegeben.
media-loop-mode = Nichts, den Titel oder die Wiedergabeliste wiederholen
media-loop-example-1 = den Titel wiederholen

## use
media-use = Den aktiven Player wählen
media-use-help = Der aktive Player ist der, auf den die Medientasten und jede Operation ohne Angabe eines Players wirken.
media-use-player = Die ID oder der Name eines Players, wie list sie zeigt
media-use-example-1 = Spotify zum aktiven Player machen

## lyrics
media-lyrics = Den Liedtext des laufenden Titels ausgeben
media-lyrics-help = Er stammt von lrclib.net, das anhand von Titel, Interpret, Album und Länge des Titels danach gefragt wird.

## watch
media-watch = Ausgeben, was gerade spielt, und bei jeder Änderung erneut
media-watch-help = Die Länge des Titels fehlt, da die eines Livestreams ständig wächst; status zeigt sie. Solange der Player nicht da ist, wird „{ media-no-player }“ ausgegeben, und die Beobachtung läuft weiter.
