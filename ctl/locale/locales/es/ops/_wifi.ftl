### lysctl wifi

wifi-summary = Las redes inalámbricas alrededor del equipo y las guardadas
wifi-connected = conectada
wifi-saved = guardada
wifi-new = nueva
wifi-label-network = Red
wifi-label-signal = Señal
wifi-label-security = Seguridad
wifi-label-wifi = Wi-Fi
wifi-error-no-wifi = este equipo no tiene Wi-Fi
wifi-error-off = el Wi-Fi está apagado; wifi power lo enciende
wifi-error-not-in-range = la red no está al alcance: { $name }
wifi-error-passphrase-needed = una red protegida necesita una contraseña: { $name }; indique la frase de acceso
wifi-error-open = una red abierta no lleva contraseña: { $name }
wifi-error-enterprise-sign-in = una red empresarial no guardada inicia sesión con ajustes EAP: { $name }; únase a ella desde el menú de red
wifi-error-enterprise-password = una red empresarial inicia sesión con ajustes EAP, no solo con una contraseña: { $name }; únase a ella desde el menú de red
wifi-error-security-not-hidden = solo una red oculta no indica cómo está protegida; diga que está oculta, u omita la seguridad
wifi-error-no-saved-network = ninguna red guardada se llama { $name }

## status
wifi-status = Mostrar si el Wi-Fi está encendido y a qué red está conectado

## watch
wifi-watch = Mostrar el estado ahora y cuando el Wi-Fi cambie de red
wifi-watch-help = Una señal que solo se vuelve más fuerte o más débil no muestra nada.

## power
wifi-power = Mostrar si el Wi-Fi está encendido, o encenderlo o apagarlo
wifi-power-help = Sin STATE se muestra el estado.
wifi-power-state = Encenderlo o apagarlo, o alternar entre ambos

## list
wifi-list = Listar las redes al alcance y las guardadas
wifi-list-help = Las redes al alcance son las detectadas hace poco; scan vuelve a buscar.
wifi-list-empty = No hay redes.

## scan
wifi-scan = Buscar redes y listar las que están al alcance
wifi-scan-empty = Ninguna red está al alcance.

## connect
wifi-connect = Conectarse a una red
wifi-connect-help = Una red guardada no necesita frase de acceso; la que se indique sustituye a la guardada. A una red que inicia sesión con una cuenta se une primero desde el menú de red, y después por su nombre.
wifi-connect-example-1 = unirse a una red pidiendo su frase de acceso
wifi-connect-example-2 = unirse a una red oculta con la frase de acceso de un archivo
wifi-connect-network = El nombre de la red
wifi-connect-passphrase = La frase de acceso de la red
wifi-connect-hidden = Buscar una red que oculta su nombre
wifi-connect-security = Cómo está protegida una red oculta, { $default } si tiene frase de acceso

## disconnect
wifi-disconnect = Salir de la red, que sigue guardada
wifi-disconnected = desconectado

## forget
wifi-forget = Eliminar una red guardada y su frase de acceso
wifi-forget-network = El nombre de una red guardada
wifi-forget-confirm = ¿Olvidar la red { $name } y su frase de acceso?
wifi-forgot = { $name } olvidada
