### lysctl media

media-summary = De mediaspelers, en wat ze afspelen
media-service = de mediadienst
media-param-player = De ID of de naam van een speler, zoals list ze toont, in plaats van de actieve
media-no-player = geen speler
media-label-player = Speler
media-label-artist = Artiest
media-label-album = Album
media-label-length = Duur
media-label-loop = Herhalen
media-label-shuffle = Willekeurig
media-error-no-player = geen speler heet { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } spelers heten { $name }; noem er een bij zijn ID
    }
media-error-not-position = { $value } is geen positie zoals 90 of 1m30s en geen stap zoals +10 of -10
media-error-no-shuffle = { $player } kan niet willekeurig afspelen
media-error-no-loop = { $player } heeft geen herhaalmodus
media-error-no-lyrics = lrclib.net heeft geen songtekst van { $title } door { $artist }

## list
media-list = De spelers tonen en de actieve markeren
media-list-empty = Er zijn geen spelers.

## status
media-status = Een speler tonen en wat hij afspeelt

## play, pause, toggle, stop, next, previous
media-play = Afspelen starten of hervatten
media-pause = Pauzeren
media-toggle = Een speler die speelt pauzeren, en een die niet speelt laten spelen
media-stop = Afspelen stoppen
media-next = Naar het volgende nummer gaan
media-previous = Teruggaan naar het vorige nummer

## position
media-position = Afdrukken of instellen hoe ver een speler in zijn nummer is
media-position-help = Zonder POSITION wordt ze afgedrukt, met de duur van het nummer als de speler die doorgeeft. Een stap stopt aan het begin en het einde van het nummer.
media-position-position = De positie, zoals 90 of 1m30s, of een stap zoals +10 of -10; een los getal is in seconden
media-position-example-1 = naar anderhalve minuut in het nummer gaan
media-position-example-2 = 10 seconden vooruitspringen
media-position-example-3 = 10 seconden teruggaan

## shuffle
media-shuffle = Afdrukken of instellen of de nummers in willekeurige volgorde spelen
media-shuffle-help = Zonder STATE wordt het afgedrukt.
media-shuffle-state = Het aan- of uitzetten, of omschakelen
media-shuffle-example-1 = het aanzetten, of uitzetten als het aanstaat

## loop
media-loop = Afdrukken of instellen wat een speler herhaalt
media-loop-help = Zonder MODE wordt het afgedrukt.
media-loop-mode = Niets, het nummer of de afspeellijst herhalen
media-loop-example-1 = het nummer herhalen

## use
media-use = De actieve speler kiezen
media-use-help = De actieve speler is die waarop de mediatoetsen en elke bewerking zonder speler werken.
media-use-player = De ID of de naam van een speler, zoals list ze toont
media-use-example-1 = Spotify de actieve speler maken

## lyrics
media-lyrics = De songtekst van het spelende nummer afdrukken
media-lyrics-help = Die komt van lrclib.net, dat erom gevraagd wordt met de titel, de artiest, het album en de duur van het nummer.

## watch
media-watch = Afdrukken wat er nu speelt, en bij elke wijziging opnieuw
media-watch-help = De duur van het nummer ontbreekt, want die van een livestream groeit steeds; status toont hem. Zolang de speler er niet is, wordt ‘{ media-no-player }’ afgedrukt en gaat het volgen door.
