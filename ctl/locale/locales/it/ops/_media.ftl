### lysctl media

media-summary = I lettori multimediali, e ciò che riproducono
media-service = il servizio multimediale
media-param-player = L’ID o il nome di un lettore, come li mostra list, invece di quello attivo
media-no-player = nessun lettore
media-label-player = Lettore
media-label-artist = Artista
media-label-album = Album
media-label-length = Durata
media-label-loop = Ripetizione
media-label-shuffle = Casuale
media-error-no-player = nessun lettore si chiama { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } lettori si chiamano { $name }; indicane uno con il suo ID
    }
media-error-not-position = { $value } non è né una posizione come 90 o 1m30s né un passo come +10 o -10
media-error-no-shuffle = { $player } non ha la riproduzione casuale
media-error-no-loop = { $player } non ha una modalità di ripetizione
media-error-no-lyrics = lrclib.net non ha il testo di { $title } di { $artist }

## list
media-list = Elenca i lettori e segna quello attivo
media-list-empty = Non ci sono lettori.

## status
media-status = Mostra un lettore e ciò che riproduce

## play, pause, toggle, stop, next, previous
media-play = Avvia o riprendi la riproduzione
media-pause = Metti in pausa
media-toggle = Metti in pausa un lettore che suona, e fai suonare uno che non lo fa
media-stop = Ferma la riproduzione
media-next = Passa al brano successivo
media-previous = Torna al brano precedente

## position
media-position = Stampa o imposta a che punto del brano è un lettore
media-position-help = Senza POSITION viene stampata, con la durata del brano se il lettore la indica. Un passo si ferma all’inizio e alla fine del brano.
media-position-position = La posizione, come 90 o 1m30s, o un passo come +10 o -10; un numero da solo è in secondi
media-position-example-1 = vai a un minuto e mezzo dall’inizio del brano
media-position-example-2 = salta 10 secondi
media-position-example-3 = torna indietro di 10 secondi

## shuffle
media-shuffle = Stampa o imposta se i brani suonano in ordine casuale
media-shuffle-help = Senza STATE viene stampato.
media-shuffle-state = Attivalo, disattivalo o alterna tra i due
media-shuffle-example-1 = attivalo, o disattivalo se è attivo

## loop
media-loop = Stampa o imposta cosa ripete un lettore
media-loop-help = Senza MODE viene stampato.
media-loop-mode = Non ripetere nulla, ripeti il brano o la playlist
media-loop-example-1 = ripeti il brano

## use
media-use = Scegli il lettore attivo
media-use-help = Il lettore attivo è quello su cui agiscono i tasti multimediali e ogni operazione che non nomina un lettore.
media-use-player = L’ID o il nome di un lettore, come li mostra list
media-use-example-1 = rendi Spotify il lettore attivo

## lyrics
media-lyrics = Stampa il testo del brano in riproduzione
media-lyrics-help = Viene da lrclib.net, a cui lo si chiede con il titolo, l’artista, l’album e la durata del brano.

## watch
media-watch = Stampa ciò che suona ora, e a ogni cambiamento
media-watch-help = La durata del brano è omessa, perché quella di una diretta cresce di continuo; status la mostra. Finché il lettore non c’è, viene stampato «{ media-no-player }» e l’osservazione continua.
