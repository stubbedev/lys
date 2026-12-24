### lysctl media

media-summary = Los reproductores multimedia, y lo que reproducen
media-service = el servicio multimedia
media-param-player = El ID o el nombre de un reproductor, tal como los muestra list, en lugar del activo
media-no-player = ningún reproductor
media-label-player = Reproductor
media-label-artist = Artista
media-label-album = Álbum
media-label-length = Duración
media-label-loop = Repetición
media-label-shuffle = Aleatorio
media-error-no-player = ningún reproductor se llama { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } reproductores se llaman { $name }; indique uno por su ID
    }
media-error-not-position = { $value } no es una posición como 90 o 1m30s ni un paso como +10 o -10
media-error-no-shuffle = { $player } no tiene reproducción aleatoria
media-error-no-loop = { $player } no tiene modo de repetición
media-error-no-lyrics = lrclib.net no tiene la letra de { $title } de { $artist }

## list
media-list = Listar los reproductores y marcar el activo
media-list-empty = No hay reproductores.

## status
media-status = Mostrar un reproductor y lo que reproduce

## play, pause, toggle, stop, next, previous
media-play = Empezar o reanudar la reproducción
media-pause = Pausar
media-toggle = Pausar un reproductor que suena y reproducir uno que no
media-stop = Detener la reproducción
media-next = Saltar a la pista siguiente
media-previous = Volver a la pista anterior

## position
media-position = Mostrar o fijar por dónde va un reproductor en su pista
media-position-help = Sin POSITION se muestra, con la duración de la pista si el reproductor la indica. Un paso se detiene al principio y al final de la pista.
media-position-position = La posición, como 90 o 1m30s, o un paso como +10 o -10; un número solo está en segundos
media-position-example-1 = ir al minuto y medio de la pista
media-position-example-2 = avanzar 10 segundos
media-position-example-3 = retroceder 10 segundos

## shuffle
media-shuffle = Mostrar o fijar si las pistas suenan en orden aleatorio
media-shuffle-help = Sin STATE se muestra.
media-shuffle-state = Activarlo, desactivarlo o alternar entre ambos
media-shuffle-example-1 = activarlo, o desactivarlo si está activo

## loop
media-loop = Mostrar o fijar lo que repite un reproductor
media-loop-help = Sin MODE se muestra.
media-loop-mode = No repetir nada, repetir la pista o la lista de reproducción
media-loop-example-1 = repetir la pista

## use
media-use = Elegir el reproductor activo
media-use-help = El reproductor activo es aquel sobre el que actúan las teclas multimedia y toda operación que no nombra ningún reproductor.
media-use-player = El ID o el nombre de un reproductor, tal como los muestra list
media-use-example-1 = hacer de Spotify el reproductor activo

## lyrics
media-lyrics = Mostrar la letra de la pista que suena
media-lyrics-help = Viene de lrclib.net, al que se le pide por el título, el artista, el álbum y la duración de la pista.

## watch
media-watch = Mostrar lo que suena ahora, y cada vez que cambie
media-watch-help = La duración de la pista se omite, porque la de una emisión en directo crece sin parar; status la muestra. Mientras el reproductor no está, se muestra «{ media-no-player }» y la vigilancia continúa.
