### lysctl secret

secret-summary = Las contraseñas y claves del depósito de claves
secret-service = el depósito de claves
secret-locked = bloqueado
secret-unlocked = desbloqueado
secret-kept = guardado
secret-deleted = eliminado
secret-label-label = Etiqueta
secret-label-attributes = Atributos
secret-label-secrets = Secretos
secret-param-item = La etiqueta o la ruta de un secreto, tal como las muestra list
secret-error-no-collection = ninguna colección se llama { $name }
secret-error-no-secret = ningún secreto se llama { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } secretos se llaman { $name }; indique uno de ellos por su ruta
    }
secret-error-not-text = el secreto no es texto, y JSON solo puede contener texto
secret-error-not-attribute = { $name } no tiene la forma NAME=VALUE
secret-error-not-path = { $name } no es una ruta del depósito de claves
secret-error-empty-label = la etiqueta está vacía

## list
secret-list = Listar los secretos, sin lo que contienen
secret-list-help = De los secretos de una colección bloqueada solo se ve la ruta.
secret-list-query = Solo aquellos cuya etiqueta, ruta o atributos contengan esto
secret-list-collection = Solo los de una colección, indicada por su etiqueta o su ruta
secret-list-empty = No se encontraron secretos en las colecciones desbloqueadas.

## get
secret-get = Mostrar lo que contiene un secreto
secret-get-help = Un depósito bloqueado se desbloquea primero, para lo cual se pide su contraseña.

## set
secret-set = Guardar un secreto en el depósito de claves
secret-set-help = Un secreto con los mismos atributos se reemplaza. Sin atributos, la etiqueta distingue los secretos.
secret-set-label = Cómo llamar al secreto
secret-set-value = Lo que contiene
secret-set-attribute = Un NAME=VALUE por el que encontrarlo, tantas veces como haga falta
secret-set-example-1 = pedir la contraseña y guardarla
secret-set-example-2 = guardarlo donde los programas buscan ese atributo

## remove
secret-remove = Eliminar un secreto del depósito de claves
secret-remove-confirm = ¿Eliminar el secreto { $name } definitivamente?

## collections
secret-collections = Listar las colecciones que contienen los secretos
secret-collections-empty = No hay colecciones.
