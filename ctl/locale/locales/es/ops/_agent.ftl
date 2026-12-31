### lysctl agent

agent-service = los agentes de programación
agent-summary = Las sesiones de los agentes de programación y sus modelos
agent-param-session = El identificador de una sesión, o su comienzo
agent-unknown = desconocido
agent-label-session = Sesión
agent-label-title = Título
agent-label-project = Proyecto
agent-label-model = Modelo
agent-label-changed = Modificada
agent-label-cost = Coste
agent-label-window = Contexto
agent-label-output = Respuesta más larga
agent-label-reads = Un millón leídos
agent-label-writes = Un millón escritos
agent-by-user = Usted
agent-by-agent = Agente
agent-by-session = Otra sesión
agent-empty = No hay sesiones.
agent-models-empty = No hay modelos. Añada un proveedor en Ajustes.
agent-error-limit = no puede haber menos que ninguna
agent-error-none-deleted = ninguna sesión eliminada tiene el identificador { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } sesiones eliminadas tienen un identificador que empieza por { $name }
    }

## run
agent-run = Preguntar a un agente y mostrar lo que responde
agent-run-help = Trabaja en el proyecto de una carpeta, en una sesión nueva si no se nombra ninguna. Una llamada que necesita aprobación se deniega en una sesión nueva, pues no hay nadie para responder. Lo que hacen las herramientas se dice en la salida de errores. Ctrl+C lo detiene.
agent-run-prompt = Qué preguntar
agent-run-input = Lo que lo acompaña, como un diff
agent-run-project = La carpeta en la que trabajar, la actual si se omite
agent-run-session = El identificador de la sesión que continuar, o su comienzo
agent-run-model = El modelo al que preguntar, como proveedor/modelo
agent-run-small-model = El modelo que escribe títulos y resúmenes, como proveedor/modelo
agent-run-effort = Cuánto piensa el modelo
agent-run-quiet = Mostrar solo la última respuesta
agent-run-approve-all = Permitir toda llamada a herramientas sin preguntar, digan lo que digan los ajustes; lo que sus reglas deniegan sigue denegado
agent-run-example-1 = Preguntar por el proyecto de esta carpeta
agent-run-example-2 = Pedir un mensaje sobre lo que muestra git diff, que se le pasa por una tubería
agent-run-waits = espera una aprobación: { $action }
agent-error-model = { $value } no es un modelo: escríbalo como proveedor/modelo
agent-error-no-prompt = no hay ninguna petición
agent-error-session-project = una sesión ya tiene un proyecto, así que no se puede indicar otro

## list
agent-list = Listar las sesiones, primero la última modificada
agent-list-project = La carpeta del único proyecto que listar
agent-list-limit = Cuántas listar como máximo

## show
agent-show = Mostrar lo que se dijo en una sesión

## rename
agent-rename = Dar otro título a una sesión
agent-rename-title = El título que tendrá

## stop
agent-stop = Detener lo que hace una sesión
agent-stop-help = Las peticiones que esperan en ella se descartan.

## delete
agent-delete = Eliminar una sesión
agent-delete-help = lysctl agent restore la recupera durante 30 días.

## restore
agent-restore = Recuperar una sesión eliminada

## models
agent-models = Listar los modelos que puede usar una sesión
agent-models-help = Lo que cuesta un modelo es por un millón de tokens, en dólares estadounidenses.

## watch
agent-watch = Mostrar las sesiones, ahora y cuando cambien
