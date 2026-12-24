### lysctl network

network-summary = Cómo está conectado el equipo, y las conexiones guardadas
network-param-connection = El nombre o el UUID de una conexión, tal como los muestra list
network-after-sign-in = tras iniciar sesión
network-label-internet = Internet
network-label-over = Por
network-label-wired = Cable
network-label-wifi = Wi-Fi
network-label-gateway = Puerta de enlace
network-label-dns = DNS
network-error-no-connection = ninguna conexión se llama { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } conexiones se llaman { $name }; nombre una de ellas por su UUID
    }
network-error-no-radio = este equipo no tiene ninguna radio que apagar

## status
network-status = Mostrar a qué está conectado el equipo

## airplane
network-airplane = Mostrar si el modo avión está activado, o activarlo o desactivarlo
network-airplane-help = El modo avión apaga todas las radios, entre ellas el Wi-Fi y el Bluetooth. Sin STATE se muestra.
network-airplane-state = Activarlo o desactivarlo, o alternar entre ambos

## list
network-list = Listar las conexiones guardadas y marcar las activas
network-list-empty = No hay ninguna conexión guardada.

## show
network-show = Mostrar una conexión guardada

## connect
network-connect = Activar una conexión guardada
network-connect-help = El escritorio pide una contraseña que no esté guardada. Para unirse a una red Wi-Fi nueva se usa wifi connect.

## disconnect
network-disconnect = Desactivar una conexión, que sigue guardada

## autoconnect
network-autoconnect = Mostrar o elegir si una conexión se activa sola
network-autoconnect-help = Sin STATE se muestra.
network-autoconnect-state = Dejar que se active sola o no, o alternar entre ambos

## proxy
network-proxy = Mostrar o elegir cómo encuentra una conexión su proxy
network-proxy-help = PROXY es { $none }, { $auto }, que pregunta a la red, o la dirección de un archivo PAC. Sin él se muestra el proxy. Un cambio se aplica la próxima vez que se active la conexión.
network-proxy-proxy = Qué usar a partir de ahora
network-proxy-none = Conectarse directamente
network-proxy-auto = Preguntar a la red

## forget
network-forget = Eliminar una conexión guardada y su contraseña
network-forget-confirm = ¿Olvidar la conexión { $name } y su contraseña?
network-forgot = { $name } olvidada

## watch
network-watch = Mostrar el estado ahora y cada vez que cambie
