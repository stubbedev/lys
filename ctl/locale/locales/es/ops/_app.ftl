### lysctl app

app-summary = Las aplicaciones instaladas, y cuál abre qué
app-param-app = El id o el nombre de una aplicación, tal como los muestra list
app-param-type = Un tipo como image/png, una extensión de archivo como .png, o el comienzo de un enlace como https:
app-label-comment = Comentario
app-label-command = Orden
app-label-opens = Abre
app-label-action = Acción
app-no-opener = ninguna aplicación abre { $type }
app-error-action-and-target = una acción no abre archivos: indique un destino o una acción, no ambos
app-error-reach-portal = contactar con el portal, que guarda sus propias aplicaciones predeterminadas
app-error-unknown-ending = no se conoce ningún tipo de archivo que termine en { $ending }
app-error-not-type = { $value } no es un tipo como image/png, .png o https:

## list
app-list = Listar las aplicaciones
app-list-all = Listar también las aplicaciones que los menús omiten
app-list-empty = No hay aplicaciones.

## show
app-show = Mostrar una aplicación, su orden y sus acciones

## start
app-start = Iniciar una aplicación, con archivos o enlaces si se indican
app-start-help = La aplicación sobrevive a la terminal desde la que se inicia.
app-start-example-1 = abrir un enlace en Firefox
app-start-example-2 = iniciarla con una de las acciones que lista show
app-start-target = Un archivo o un enlace que abrir
app-start-action = Una de las acciones de la aplicación

## run
app-run = Ejecutar una orden que sobrevive a la terminal
app-run-help = La orden se ejecuta sin shell y sin entrada ni salida, en el directorio actual. Ponga -- delante de una que tenga opciones propias.
app-run-example-1 = reproducir un archivo hasta que se cierre mpv
app-run-example-2 = ejecutar una línea de shell
app-run-command = El programa, y después sus argumentos

## openers
app-openers = Listar las aplicaciones que abren un tipo y marcar la predeterminada
app-openers-example-1 = listar lo que abre un documento PDF
app-openers-empty = Ninguna aplicación abre este tipo.

## default
app-default = Mostrar o elegir la aplicación que abre un tipo
app-default-help = Sin APP se muestra la predeterminada.
app-default-example-1 = mostrar lo que abre un documento PDF
app-default-example-2 = abrir los enlaces en Firefox
app-default-app = El id o el nombre de la aplicación que usar a partir de ahora

## reset-default
app-reset-default = Dejar que el sistema vuelva a elegir la aplicación que abre un tipo
