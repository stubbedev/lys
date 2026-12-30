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
