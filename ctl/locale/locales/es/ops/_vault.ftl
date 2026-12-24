### lysctl vault

vault-summary = La caja fuerte de Bitwarden
vault-service = la caja fuerte
vault-now = ahora
vault-the-vault = La caja fuerte
vault-locked = bloqueada
vault-label-items = Elementos
vault-label-synced = Sincronizada
vault-label-syncing = Sincronizando
vault-label-error = Error
vault-label-username = Usuario
vault-label-fields = Campos
vault-error-no-field = { $name } no tiene ningún campo que mostrar
vault-error-no-item = ningún elemento se llama { $name }
vault-error-several-items =
    { $count ->
       *[other] { $count } elementos se llaman { $name }; indique uno por su ID
    }
vault-error-reprompt = indique la contraseña maestra

## status
vault-status = Mostrar si la caja fuerte está abierta y para qué cuenta

## list
vault-list = Listar los elementos de la caja fuerte, sin su contenido
vault-list-query = Solo los que tienen estas palabras en el nombre, el usuario, la carpeta o las direcciones
vault-list-empty = No se encontró ningún elemento.

## get
vault-get = Mostrar un campo de un elemento
vault-get-help = Sin FIELD es el primero del elemento, que en un inicio de sesión es la contraseña.
vault-get-item = El nombre o el ID de un elemento, tal como los muestra list
vault-get-field = Qué mostrar de él
vault-get-password = La contraseña maestra, para un elemento que la pide
vault-get-example-1 = mostrar el código de este momento
vault-get-example-2 = pedir la contraseña maestra que necesita un elemento protegido

## lock
vault-lock = Bloquear la caja fuerte

## sync
vault-sync = Volver a descargar la caja fuerte abierta desde su servidor
