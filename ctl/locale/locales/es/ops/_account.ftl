### lysctl account

account-summary = Las cuentas del correo, los calendarios y los contactos
account-service = el servicio de cuentas
account-label-provider = Proveedor
account-label-services = Se usa para
account-label-imap = Servidor de entrada
account-label-smtp = Servidor de salida
account-label-caldav = Calendarios
account-label-carddav = Contactos
account-label-synced = Última sincronización
account-label-client = Id de cliente
account-label-guide = Guía
account-param-service = El servicio
account-param-password = La contraseña de la cuenta
account-empty = No hay ninguna cuenta configurada.

## list
account-list = Listar las cuentas y cómo están sus servicios

## show
account-show = Mostrar una cuenta con sus servidores

## add
account-add = Añadir una cuenta por su dirección
account-add-help = Se buscan sus servidores, y solo hay que indicar los que no se encuentren. Una cuenta de Google o Microsoft 365 no necesita contraseña: inicia sesión después con sign-in.
account-add-example = configurar correo y calendarios y pedir la contraseña
account-add-address = La dirección de correo
account-add-name = Cómo llamar a la cuenta, su dirección si no se indica
account-add-person = Tu nombre, como lo ven los destinatarios
account-add-service = Para qué se usa la cuenta, tantas veces como haga falta; correo si no se indica
account-add-mail-server = El servidor de { $protocol }, como HOST o HOST:PUERTO; el puerto de STARTTLS lo elige
account-add-dav-server = La dirección https del servidor de { $protocol }
account-add-username = El nombre de usuario en los servidores, la dirección si no se indica
account-added = añadida
account-added-sign-in = añadida; sign-in inicia la sesión
account-error-no-server = no se ha encontrado ningún servidor { $protocol } para { $address }; indícalo con { $flag }
account-error-no-password = esta cuenta necesita su contraseña: { $flag }
account-error-bad-server = { $value } no es HOST ni HOST:PUERTO
account-error-bad-name = { $name } no tiene letras de la a a la z ni cifras
account-error-taken = ya hay una cuenta con el id { $name }

## remove
account-remove = Olvidar una cuenta con sus contraseñas y su inicio de sesión
account-remove-confirm = ¿Olvidar la cuenta { $name } con sus contraseñas?
account-removed = olvidada

## use
account-use = Activar o desactivar un servicio de una cuenta
account-use-help = Si falta un servidor para ello, se busca. Si el inicio de sesión aún no permite el servicio, el siguiente sign-in lo pide.
account-use-state = Si la cuenta se usa para ello

## password
account-password = Cambiar la contraseña de una cuenta
account-password-service = Solo para este servicio, que tendrá entonces su propia contraseña
account-password-kept = contraseña guardada

## sign-in
account-sign-in = Empezar a iniciar sesión en una cuenta en un navegador
account-sign-in-help = Muestra la dirección de la página en la que iniciar sesión. Los servicios de la cuenta se conectan cuando se ha hecho allí; list muestra cómo están.

## sync
account-sync = Sincronizar una cuenta ahora
account-sync-help = Vuelve en cuanto los servicios de la cuenta han empezado a buscar, no cuando han terminado; list muestra cómo están.
account-syncing = buscando cambios

## clients
account-clients = Listar los clientes OAuth con los que inician sesión las cuentas
account-clients-empty = No se inicia sesión así en ningún proveedor.

## set-client
account-set-client = Fijar el cliente OAuth de un proveedor
account-set-client-help = lys no tiene un cliente propio. clients muestra la guía para conseguir uno.
account-set-client-provider = El proveedor, como lo muestra clients
account-set-client-id = El id de cliente
account-set-client-secret = El secreto de cliente, si el proveedor da uno

## watch
account-watch = Mostrar las cuentas y su estado, ahora y cuando cambien
