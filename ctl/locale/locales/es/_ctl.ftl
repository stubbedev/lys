### lysctl y lys-mcp: lo que dice cada orden

ctl-summary = Controlar el escritorio lys

## Help
ctl-title-usage = Uso:
ctl-title-arguments = Argumentos
ctl-title-options = Opciones
ctl-title-commands = Órdenes
ctl-title-examples = Ejemplos
ctl-title-more = Más
ctl-title-exit-status = Estado de salida
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Multimedia y captura
ctl-area-system = Sistema
ctl-area-apps = Aplicaciones
ctl-option-json = Mostrar el resultado como JSON, y una vigilancia como una línea por valor
ctl-option-help = Mostrar cómo se usa la orden
ctl-option-version = Mostrar la versión
ctl-option-yes = Hacerlo sin preguntar
ctl-command-help = Mostrar cómo se usa una orden
ctl-command-completion = Mostrar los autocompletados de un shell
ctl-command-man = Mostrar la página de manual
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } si se omite)
ctl-param-secret = { $help } ({ $stdin } lo pide, o lee la entrada estándar)
ctl-param-stdin = { $help } ({ $stdin } lee la entrada estándar)
ctl-exit-done = hecho
ctl-exit-failed = falló
ctl-exit-misused = la línea de órdenes es incorrecta
ctl-exit-not-running = el servicio no está en marcha
ctl-exit-refused = rechazado o cancelado
ctl-exit-other-version = el servicio habla otra versión de su protocolo
ctl-run-help = Ejecute «{ $command }» para ver cómo se usa.
ctl-version = { $program } versión { $version }
ctl-man-section = Órdenes de usuario
ctl-man-name = Nombre
ctl-man-synopsis = Sinopsis
ctl-effect-read = No cambia nada.
ctl-effect-write = Cambia lo que se puede volver a cambiar.
ctl-effect-destructive = Lo que hace no se puede deshacer.
ctl-effect-undoes = La orden que muestra lo deshace.
ctl-effect-undoes-sometimes = Lo que hace no se puede deshacer, salvo que muestre la orden que lo deshace.
ctl-effect-confirms = Puede preguntar antes; { $flag } responde que sí.
ctl-content-help = Se muestra byte a byte. En JSON es texto, o datos en base64 cuando no es texto UTF-8.

## Questions
ctl-confirm-choices = [s/N]
ctl-confirm-yes-short = s
ctl-confirm-yes = sí
ctl-enter-secret = { $what }:
ctl-secret-value = el valor

## Results
ctl-yes = sí
ctl-no = no

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } no está en marcha
ctl-error-not-running-provided = { $service } no está en marcha (lo proporciona { $provider })
ctl-error-timeout = { $service } no respondió a tiempo
ctl-error-missing = falta { $name }
ctl-error-no-parameter = no hay ningún parámetro { $name }
ctl-error-not-one-of = { $value } no es uno de { $values }
ctl-error-not-duration = { $value } no es una duración como 30s o 5m
ctl-error-not-utf8 = no es texto UTF-8
ctl-error-not-boolean = { $value } no es ni true ni false
ctl-error-not-number = { $value } no es un número
ctl-error-not-natural = { $value } no es un número entero de 0 a { $largest }
ctl-error-not-integer = { $value } no es un número entero
ctl-error-not-array = { $name }: { $value } no es un array
ctl-error-not-json-type = { $name }: { $value } no es un valor JSON de tipo { $type }
ctl-error-not-level = { $value } no es ni un nivel de 0 a 100 ni un paso como +5 o -10
ctl-error-empty = está vacío
ctl-error-no-path = "" no es una ruta
ctl-error-find-file = encontrar el archivo { $value }
ctl-error-unknown-account = cuenta desconocida: { $name }
ctl-error-unknown-folder = carpeta desconocida: { $name }
ctl-error-unknown-app = aplicación desconocida: { $name }
ctl-error-unknown-path = ruta desconocida: { $name }
ctl-error-unknown-launcher-row = fila del lanzador desconocida: { $name }
ctl-error-write-json = escribir el resultado como JSON
ctl-error-write-result = escribir el resultado
ctl-error-nobody-to-ask = { $question } No hay nadie a quien preguntar; { $flag } responde que sí
ctl-error-read-answer = leer la respuesta
ctl-error-cancelled = cancelado
ctl-error-secret-on-command-line = { $name }: un secreto no debe ir en la línea de órdenes; indique { $stdin } para que se pida, o para leerlo de la entrada estándar
ctl-error-stdin-taken = { $name }: la entrada estándar ya se leyó para otro valor
ctl-error-read-stdin = { $name }: leer la entrada estándar
ctl-error-too-many = { $value } es un argumento de más
ctl-error-no-command = no hay ninguna orden { $command }
ctl-error-no-command-near = no hay ninguna orden { $command }; ¿quiso decir { $near }?
ctl-error-flag-value = argumento { $value } no válido para la opción «{ $flag }»
ctl-error-no-flag = opción desconocida: { $flag }
ctl-error-flag-needs-value = la opción necesita un argumento: { $flag }
ctl-error-flag-syntax = sintaxis de opción incorrecta: { $flag }
ctl-error-shell = SHELL es uno de { $shells }
ctl-error-write-completions = escribir los autocompletados de { $shell }
ctl-error-write-manual = escribir la página de manual
ctl-error-read-terminal = leer los ajustes del terminal
ctl-error-hide-typing = evitar que el terminal muestre lo que se escribe
ctl-error-show-typing = hacer que el terminal vuelva a mostrar lo que se escribe
ctl-error-not-connected = este programa no está conectado al bus
ctl-error-close-bus = cerrar la conexión con el bus

## Services
ctl-service-compositor = el compositor
ctl-service-shell = el shell

## What several nouns share
ctl-on = activado
ctl-off = desactivado
ctl-workspace-help = Un área de trabajo es su número, el nombre que le da una regla de áreas de trabajo, e+1 o e-1 para la siguiente o la anterior abierta de todas las salidas, m+1 o m-1 para la de la salida activa, vacío para el número libre más bajo, o previous para la que se mostraba antes.
ctl-toward-output = su nombre, una dirección desde la salida activa, o next
ctl-error-no-focused-output = ninguna salida tiene el foco
ctl-error-no-output-called = ninguna salida se llama { $name }
ctl-error-any-window = esto puede afectar a cualquier ventana, y hay abierta una que no se debe alcanzar
ctl-error-no-app-called = ninguna aplicación se llama { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } aplicaciones se llaman { $name }; indique una por su id
    }
ctl-to-undo = para deshacer:
ctl-undo = Deshacer un cambio
ctl-undo-help = Un cambio puede deshacerse una vez, mientras { $program } esté en marcha.
ctl-undo-change = Lo que mostró el cambio
ctl-edit-clear = Una parte que dejar vacía; puede repetirse
ctl-error-edit-nothing = no hay nada que cambiar: indique qué debe ser otro o qué vaciar
ctl-error-edit-both = { $part } se indica y a la vez se vacía
ctl-error-edit-empty = { $part } se indica sin nada: vacíelo con { $flag }
ctl-param-account = El nombre, la dirección o el id de una cuenta
ctl-error-no-account-called = ninguna cuenta se llama { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } cuentas se llaman { $name }; indique una por su id
    }
ctl-error-connection-gone = la conexión { $uuid } ya no existe

## Labels that many results have
ctl-label-name = Nombre
ctl-label-state = Estado
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Salida
ctl-label-app = Aplicación
ctl-label-device = Dispositivo
ctl-label-size = Tamaño
ctl-label-icon = Icono
ctl-label-kind = Tipo
ctl-label-address = Dirección
ctl-label-workspace = Área de trabajo
ctl-label-volume = Volumen
ctl-label-muted = Silenciado
ctl-label-used = Usado
ctl-label-title = Título
ctl-label-profile = Perfil
ctl-label-folder = Carpeta
ctl-label-file = Archivo
ctl-label-path = Ruta
ctl-label-description = Descripción
ctl-label-account = Cuenta
ctl-label-layout = Disposición
ctl-label-type = Tipo
ctl-label-status = Estado
ctl-label-total = Total
ctl-label-available = Disponible
ctl-label-modified = Modificado
ctl-label-date = Fecha
ctl-label-automatic = Automático
ctl-label-port = Puerto
ctl-label-error = Error
