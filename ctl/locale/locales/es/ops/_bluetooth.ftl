### lysctl bluetooth

bluetooth-summary = El adaptador Bluetooth y los dispositivos cercanos
bluetooth-connected = conectado
bluetooth-paired = emparejado
bluetooth-new = nuevo
bluetooth-scanning = buscando
bluetooth-label-battery = Batería
bluetooth-label-trusted = De confianza
bluetooth-label-signal = Señal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Conectados
bluetooth-label-discoverable = Visible
bluetooth-label-scanning = Buscando
bluetooth-param-device = El nombre o la dirección de un dispositivo, tal como los muestra list
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, que no da su nombre ({ $details })
bluetooth-identity-renamed = { $name }, que se llama a sí mismo { $itself } ({ $details })
bluetooth-error-no-device = ningún dispositivo se llama { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } dispositivos se llaman { $name }; indique uno de ellos por su dirección
    }
bluetooth-error-no-adapter = este equipo no tiene adaptador Bluetooth
bluetooth-error-off = está apagado; bluetooth power lo enciende
bluetooth-error-gone = el dispositivo { $address } ya no está

## status
bluetooth-status = Mostrar el adaptador y lo que está conectado

## watch
bluetooth-watch = Mostrar el estado ahora y cada vez que cambie

## power
bluetooth-power = Mostrar si Bluetooth está encendido, o encenderlo o apagarlo
bluetooth-power-help = Sin STATE se muestra el estado.
bluetooth-power-state = Encenderlo o apagarlo, o alternar entre ambos

## discoverable
bluetooth-discoverable = Mostrar o establecer si otros dispositivos pueden encontrar este equipo
bluetooth-discoverable-help = Sin STATE se muestra. El adaptador lo desactiva por sí solo al cabo de un rato.
bluetooth-discoverable-state = Dejar que lo encuentren o no, o alternar entre ambos

## name
bluetooth-name = Mostrar o establecer el nombre que ven otros dispositivos
bluetooth-name-help = Sin NAME se muestra el nombre.
bluetooth-name-name = Cómo llamar a este equipo

## list
bluetooth-list = Listar los dispositivos y marcar los conectados
bluetooth-list-help = Los dispositivos son los emparejados y los detectados hace poco; scan busca más.
bluetooth-list-empty = No hay dispositivos.

## scan
bluetooth-scan = Buscar dispositivos y listarlos
bluetooth-scan-help = Un dispositivo solo se anuncia mientras está encendido y listo para emparejarse.
bluetooth-scan-for = Cuánto tiempo buscar, como máximo { $longest }
bluetooth-scan-empty = No se detectó ningún dispositivo.
bluetooth-error-scan-time = { $time } no es un tiempo de búsqueda válido, que es como máximo { $longest }

## show
bluetooth-show = Mostrar un dispositivo, su batería y su señal

## connect
bluetooth-connect = Conectar un dispositivo, emparejándolo antes si es nuevo
bluetooth-connect-help = El escritorio pide el código cuando el emparejamiento lo necesita. Un dispositivo que nunca se emparejó debe estar listo para emparejarse y haber sido detectado por scan justo antes.
bluetooth-consent-connect = ¿Conectar { $device }? Está emparejado, pero no es de confianza.
bluetooth-consent-pair = ¿Emparejar con { $device }? A partir de entonces se conecta sin preguntar, y un teclado o un ratón controla este equipo.

## disconnect
bluetooth-disconnect = Desconectar un dispositivo, que sigue emparejado

## forget
bluetooth-forget = Quitar un dispositivo y su emparejamiento
bluetooth-forget-help = Para volver a usar el dispositivo hay que emparejarlo de nuevo.
bluetooth-forget-confirm = ¿Olvidar { $device } y su emparejamiento?
bluetooth-forgot = { $device } olvidado

## trust
bluetooth-trust = Mostrar o establecer si un dispositivo se conecta sin preguntar
bluetooth-trust-help = Sin STATE se muestra.
bluetooth-trust-state = Confiar en él o no, o alternar entre ambos

## rename
bluetooth-rename = Dar a un dispositivo un nombre propio
bluetooth-rename-name = Cómo llamarlo
