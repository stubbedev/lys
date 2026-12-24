### lysctl audio

audio-summary = El volumen, el silencio, los dispositivos de sonido y las aplicaciones que reproducen
audio-service = el servicio de audio
audio-muted = silenciado
audio-unmuted = con sonido
audio-none = ninguno
audio-param-device = El nombre o la descripción de un dispositivo, tal como los muestra list
audio-param-app = El nombre de una aplicación, o su ID tal como lo muestra apps cuando hay varias
audio-param-input = La entrada (micrófono) en lugar de la salida (altavoces)
audio-label-card = Tarjeta
audio-error-no-output = ninguna salida se llama { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } salidas se llaman { $name }; indique una por su nombre
    }
audio-error-no-input = ninguna entrada se llama { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } entradas se llaman { $name }; indique una por su nombre
    }
audio-error-no-default-output = no hay ninguna salida predeterminada
audio-error-no-default-input = no hay ninguna entrada predeterminada
audio-error-no-app = ninguna aplicación se llama { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } aplicaciones se llaman { $name }; indique una por su ID
    }
audio-error-no-card = ninguna tarjeta se llama { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } tarjetas se llaman { $name }; indique una por su nombre
    }
audio-error-device-and-app = indique un dispositivo o una aplicación, no ambos

## status
audio-status = Mostrar el dispositivo en uso, u otro, y cómo está ajustado

## volume
audio-volume = Mostrar o ajustar el volumen
audio-volume-help = Sin LEVEL se muestra el volumen. El silencio se queda como está.
audio-volume-level = El nivel de 0 a 100, o un paso como +5 o -10
audio-volume-example-1 = poner la salida al 50 %
audio-volume-example-2 = subirlo 5 puntos
audio-volume-example-3 = bajar el micrófono 10 puntos
audio-volume-example-4 = poner lo que reproduce Firefox al 30 %

## mute
audio-mute = Mostrar o ajustar el silencio
audio-mute-help = Sin STATE se muestra el silencio.
audio-mute-state = Silenciar, quitar el silencio o alternar entre ambos
audio-mute-example-1 = silenciar la salida, o quitarle el silencio
audio-mute-example-2 = silenciar el micrófono

## list
audio-list = Listar los dispositivos y marcar el que está en uso
audio-list-empty = No hay dispositivos.

## use
audio-use = Elegir el dispositivo que se usa
audio-use-example-1 = reproducir por ese dispositivo

## watch
audio-watch = Mostrar el dispositivo en uso y su volumen, ahora y cuando cambien

## apps
audio-apps = Listar las aplicaciones que reproducen o graban
audio-apps-empty = Ninguna aplicación está en un dispositivo.

## move
audio-move = Mover una aplicación a otro dispositivo
audio-move-example-1 = reproducir lo que reproduce Firefox por ese dispositivo

## cards
audio-cards = Listar las tarjetas de sonido y el perfil de cada una
audio-cards-empty = No hay tarjetas de sonido.

## profile
audio-profile = Mostrar o ajustar el perfil de una tarjeta de sonido
audio-profile-help = Sin PROFILE se muestra. Los perfiles son los que permite lo que está conectado.
audio-profile-card = El nombre o la descripción de una tarjeta, tal como los muestra cards
audio-profile-profile = El perfil al que cambiar
