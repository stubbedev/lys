calendar-date = { $day } de { $month } de { $year }
calendar-long-date = { $weekday }, { $day } de { $month } de { $year }
calendar-month = { $month } de { $year }
calendar-months = { $from } – { $to } de { $year }
calendar-months-years = { $from } de { $from-year } – { $to } de { $year }
calendar-week-number = Semana { $number }

calendar-view-choose = Vista
calendar-view-day = Día
calendar-view-work-week = Semana laboral
calendar-view-week = Semana
calendar-view-month = Mes
calendar-view-year = Año
calendar-view-agenda = Agenda
calendar-view-todos = Tareas

calendar-view-show-all = Mostrar todos los eventos de todo el día
calendar-view-show-fewer = Mostrar menos eventos de todo el día
calendar-all-day = Todo el día
calendar-today = Hoy
calendar-tomorrow = Mañana
calendar-yesterday = Ayer
calendar-busy = Ocupado
calendar-untitled = Sin título
calendar-view-tentative = provisional
calendar-view-declined = rechazado
calendar-view-busy = ocupado
calendar-view-no-events = Sin eventos
calendar-view-more = { $shown } más
calendar-view-events =
    { $count ->
        [one] { $shown } evento
       *[other] { $shown } eventos
    }
calendar-new-event = Nuevo evento
calendar-previous-month = Mes anterior
calendar-next-month = Mes siguiente

calendar-previous = Atrás
calendar-previous-days = 3 días anteriores
calendar-next = Adelante
calendar-next-days = 3 días siguientes
calendar-go-to-date = Ir a la fecha
calendar-next-pane = Panel siguiente
calendar-sidebar-toggle = Mostrar u ocultar la barra lateral
calendar-sidebar-show = Mostrar barra lateral
calendar-sidebar-hide = Ocultar barra lateral
calendar-sidebar-close = Cerrar la barra lateral
calendar-sync = Sincronizar ahora
calendar-undo = Deshacer
calendar-redo = Rehacer
calendar-declined-toggle = Mostrar u ocultar los eventos rechazados
calendar-accounts = Cuentas…
calendar-settings = Ajustes…
calendar-settings-failed = No se pudieron abrir los Ajustes
calendar-shortcuts = Atajos de teclado
calendar-keys-views = Vistas
calendar-keys-days = Días
calendar-keys-changes = Cambios
calendar-keys-window = Ventana

calendar-calendars = Calendarios
calendar-kind-local = En este equipo
calendar-kind-folder = Carpetas
calendar-kind-subscription = Suscripciones
calendar-kind-online = En línea
calendar-kind-contacts = Contactos
calendar-state-offline = Sin conexión
calendar-state-syncing = Sincronizando
calendar-state-sign-in = Hay que iniciar sesión

calendar-unavailable = No hay calendarios que mostrar
calendar-unavailable-why = El servicio de calendario no respondió.
calendar-try-again = Reintentar
calendar-cancel = Cancelar
calendar-close = Cerrar
calendar-read-failed = No se pudieron leer algunos días.
calendar-offline = Sin conexión. Los cambios se enviarán cuando haya conexión.
calendar-offline-waiting =
    { $count ->
        [one] Sin conexión. { $count } cambio se enviará cuando haya conexión.
       *[other] Sin conexión. { $count } cambios se enviarán cuando haya conexión.
    }
calendar-problems =
    { $count ->
        [one] 1 cambio necesita su atención
       *[other] { $count } cambios necesitan su atención
    }
calendar-problems-show = Mostrar
calendar-problem-refused = El servidor no aceptó este cambio.
calendar-problem-not-deleted = El servidor no eliminó esto.
calendar-problem-unsent = No se pudo enviar el mensaje sobre esto.
calendar-problem-copied = Esto se cambió en dos sitios. Ahora tiene los dos.
calendar-problem-revived = Esto se eliminó en otro sitio después de que lo cambiara. Ha vuelto.
calendar-problem-restored = Esto se cambió en otro sitio después de que lo eliminara. Ha vuelto.
calendar-problem-drop = Deshacer mi cambio
calendar-problem-do-not-send = No enviar
calendar-problem-seen = Aceptar
calendar-problem-dropped = Se deshizo su cambio
calendar-sync-failed = No se pudieron sincronizar los calendarios
calendar-change-failed = No se pudo guardar el cambio
calendar-undo-changed = Se ha modificado desde entonces y no se puede deshacer
calendar-undo-failed = No se pudo deshacer el cambio
calendar-todo-done = Tarea completada
calendar-todo-reopened = Tarea reabierta

calendar-short-date = { $weekday }, { $day } { $month }
calendar-short-date-year = { $weekday }, { $day } { $month } { $year }

calendar-event = Evento
calendar-event-title = Título
calendar-event-when = Cuándo
calendar-event-where = Dónde
calendar-event-calendar = Calendario
calendar-event-people = Personas
calendar-event-call = Llamada
calendar-event-note = Nota
calendar-event-reminder = Recordatorio
calendar-event-repeat = Repetición
calendar-event-link = Enlace
calendar-event-busy = Mostrar como ocupado
calendar-event-private = Privado
calendar-event-more = Más…
calendar-starts-on = Empieza el
calendar-starts-at = Empieza a las
calendar-ends-on = Termina el
calendar-ends-at = Termina a las
calendar-join = Unirse
calendar-add = Añadir
calendar-save = Guardar
calendar-delete = Eliminar
calendar-organizer = Organiza
calendar-answer-accepted = Asistirá
calendar-answer-declined = No asistirá
calendar-answer-tentative = Quizás
calendar-answer-none = Sin respuesta aún

calendar-repeat-none = No se repite
calendar-repeat-workdays = Cada día laborable
calendar-repeat-custom = Repetición propia
calendar-repeat-days =
    { $count ->
        [one] Cada día
       *[other] Cada { $count } días
    }
calendar-repeat-weeks =
    { $count ->
        [one] Cada semana
       *[other] Cada { $count } semanas
    }
calendar-repeat-months =
    { $count ->
        [one] Cada mes
       *[other] Cada { $count } meses
    }
calendar-repeat-years =
    { $count ->
        [one] Cada año
       *[other] Cada { $count } años
    }
calendar-repeat-on = { $every }: { $days }
calendar-repeat-until = { $every } hasta el { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } vez
       *[other] { $every }, { $count } veces
    }

calendar-remind-none = Sin recordatorio
calendar-remind-start = Al empezar
calendar-remind-custom = A una hora propia
calendar-remind-minutes =
    { $count ->
        [one] { $count } minuto antes
       *[other] { $count } minutos antes
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } hora antes
       *[other] { $count } horas antes
    }
calendar-remind-days =
    { $count ->
        [one] { $count } día antes
       *[other] { $count } días antes
    }
calendar-remind-day =
    { $count ->
        [0] El mismo día a las { $time }
        [one] El día antes a las { $time }
       *[other] { $count } días antes a las { $time }
    }

calendar-ask-save = ¿Guardar los cambios?
calendar-ask-change = ¿Cuáles cambiar?
calendar-ask-remove = ¿Eliminar el evento?
calendar-ask-delete = ¿Cuáles eliminar?
calendar-ask-delete-originals = ¿Eliminar también el original?
calendar-delete-originals-note = { $count ->
    [one] Esta tarea se le asignó en un documento o un chat. Al eliminarla se elimina allí el original, que no se puede recuperar.
   *[other] { $count } de estas tareas se le asignaron en un documento o un chat. Al eliminarlas se eliminan allí los originales, que no se pueden recuperar.
}
calendar-delete-originals = Eliminar también allí
calendar-ask-move-originals = ¿Mover y eliminar el original?
calendar-move-originals-note = { $count ->
    [one] Esta tarea se le asignó en un documento o un chat. Al moverla a otra lista se elimina allí el original, que no se puede recuperar.
   *[other] { $count } de estas tareas se le asignaron en un documento o un chat. Al moverlas a otra lista se eliminan allí los originales, que no se pueden recuperar.
}
calendar-move-originals = Mover y eliminar allí
calendar-scope-this = Solo este
calendar-scope-later = Este y los siguientes
calendar-scope-all = Todos
calendar-tell-guests = Avisar a los invitados
calendar-server-tells-guests = El servidor del calendario avisa a los invitados por sí mismo.
calendar-server-tells-organizer = El servidor del calendario avisa al organizador de que no vas a asistir.

calendar-no-calendar = No hay ningún calendario al que añadir
calendar-read-only = Este calendario no se puede cambiar
calendar-read-event-failed = No se pudo leer el evento
calendar-read-todo-failed = No se pudo leer la tarea
calendar-event-gone = El evento ya no está
calendar-todo-gone = La tarea ya no está
calendar-event-added = Evento añadido
calendar-event-changed = Evento cambiado
calendar-event-moved = Evento movido
calendar-event-deleted = Evento eliminado
calendar-event-kept = Evento sin cambios
calendar-event-edit = Editar

calendar-todo = Tarea
calendar-open-message = Abrir el mensaje
calendar-open-note = Abrir la nota
calendar-open-contact = Abrir el contacto
calendar-open-event = Abrir el evento
calendar-open-todo = Abrir la tarea
calendar-open-day = Abrir el día
calendar-open-link = Abrir
calendar-todo-new = Nueva tarea
calendar-todo-add = Añadir una tarea
calendar-todo-day = Día
calendar-todo-no-day = Sin día
calendar-todo-time = Hora
calendar-todo-priority = Prioridad
calendar-todo-list = Lista
calendar-todo-added = Tarea añadida
calendar-todo-changed = Tarea cambiada
calendar-todo-kept = Tarea sin cambios
calendar-todo-moved = Tarea movida
calendar-todo-deleted = Tarea eliminada
calendar-todos-upcoming = Próximas
calendar-todos-all = Todas
calendar-todos-late = Atrasadas
calendar-todos-done = Hechas
calendar-todos-none = Nada que hacer
calendar-todos-none-why = Escribe arriba lo que haya, con un día si lo tiene.
calendar-todos-none-today = Todo hecho por hoy
calendar-todos-none-today-why = No queda nada. Disfruta del resto del día.
calendar-todos-none-sifted = Nada coincide
calendar-todos-none-sifted-why = Quita un filtro arriba para ver más.
calendar-todos-all-title = Todas las tareas
calendar-todos-show = Mostrar en el calendario
calendar-no-list = No hay ninguna lista a la que añadir
calendar-priority-none = Sin prioridad
calendar-priority-high = Prioridad alta
calendar-priority-medium = Prioridad media
calendar-priority-low = Prioridad baja
calendar-keys-chosen = Evento o tarea elegidos
calendar-open = Abrir
calendar-todo-check = Marcar como hecha
calendar-todo-up = Subir la tarea
calendar-todo-down = Bajar la tarea
calendar-todo-nest = Hacerla parte de la tarea de arriba
calendar-todo-unnest = Sacarla de su tarea
calendar-arrange = Agrupar, ordenar y filtrar
calendar-group = Agrupar
calendar-sort = Ordenar
calendar-sort-placed = Como en la lista
calendar-sort-day = Por día
calendar-sort-priority = Por prioridad
calendar-sort-name = Por nombre
calendar-todo-tag = Etiqueta
calendar-sift-none = Mostrar todo
calendar-sift-drop = Dejar de filtrar por { $filter }
calendar-group-nothing = Sin agrupar
calendar-group-list = Por lista
calendar-group-day = Por día
calendar-group-priority = Por prioridad
calendar-group-add = Añadir una tarea a { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } tarea
   *[other] { $count } tareas
}
calendar-todos-week = Esta semana
calendar-todos-later = Más adelante
calendar-todo-parts = { $done } de { $all } partes hechas
calendar-todo-set-day = Poner día
calendar-todo-set-priority = Poner prioridad
calendar-todo-set-list = Mover a una lista
calendar-todo-choose-day = Elegir un día…
calendar-next-week = La próxima semana
calendar-todo-reopen = Volver a abrir
calendar-todo-fold = Plegar o desplegar
calendar-todo-layout = Cambiar entre lista y tablero
calendar-todos-as-list = Lista
calendar-todos-as-board = Tablero
calendar-todo-carry = Mover la tarea a la columna siguiente
calendar-todo-literal = Dejar como texto
calendar-todo-parts-title = Partes
calendar-todo-part-add = Añadir una parte

calendar-answer-accept = Aceptar
calendar-answer-decline = Rechazar
calendar-answered-accepted = Invitación aceptada
calendar-answered-tentative = Has respondido quizás
calendar-answered-declined = Invitación rechazada
calendar-invited-by = { $who } te invita
calendar-people-suggestions = Personas encontradas
calendar-people-remove = Quitar a { $who }
calendar-people-free = Todos están libres entonces
calendar-people-unknown = No se sabe cuándo puede venir { $who }.
calendar-people-unread = «{ $text }» no es una dirección y no se ha invitado
calendar-find-time = Buscar una hora
calendar-find-time-none = Ninguna hora de las próximas dos semanas les va bien a todos
calendar-find-time-failed = No se pudo buscar una hora
calendar-repeat-choose = Personalizada…
calendar-repeat-every = Cada
calendar-repeat-unit = Unidad
calendar-repeat-weekdays = Días de la semana
calendar-repeat-month-day = Día del mes
calendar-repeat-ends = Termina
calendar-repeat-never = No termina
calendar-repeat-end-on = Hasta
calendar-repeat-end-after = Número de veces
calendar-repeat-count = Número de veces
calendar-repeat-last-day = Último día
calendar-repeat-day-number = el día { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } no puede entonces.
       *[other] { $who } no pueden entonces.
    }
calendar-unit-days =
    { $count ->
        [one] día
       *[other] días
    }
calendar-unit-weeks =
    { $count ->
        [one] semana
       *[other] semanas
    }
calendar-unit-months =
    { $count ->
        [one] mes
       *[other] meses
    }
calendar-unit-years =
    { $count ->
        [one] año
       *[other] años
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] el primer { $weekday }
        [second] el segundo { $weekday }
        [third] el tercer { $weekday }
        [fourth] el cuarto { $weekday }
        [fifth] el quinto { $weekday }
       *[last] el último { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] el primer { $weekday }
        [second] el segundo { $weekday }
        [third] el tercer { $weekday }
        [fourth] el cuarto { $weekday }
        [fifth] el quinto { $weekday }
       *[last] el último { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] el primer { $weekday }
        [second] el segundo { $weekday }
        [third] el tercer { $weekday }
        [fourth] el cuarto { $weekday }
        [fifth] el quinto { $weekday }
       *[last] el último { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Más
calendar-keys-files = Archivos e impresión
calendar-print = Imprimir…
calendar-print-failed = No se pudo imprimir
calendar-import = Importar…
calendar-import-to = ¿A qué calendario añadir «{ $name }»?
calendar-file-failed = No se pudo abrir «{ $name }»
calendar-file-unknown = «{ $name }» no es un calendario, una persona ni un correo
calendar-dropped = Lo que has soltado
calendar-received = El evento está al día con el mensaje
calendar-received-unknown = Trata de un evento que no está en tus calendarios
calendar-export = Exportar…
calendar-export-which = ¿Qué calendario exportar?
calendar-export-failed = No se pudo guardar «{ $name }»
calendar-exported = «{ $name }» guardado
calendar-subscribe-to = ¿Suscribirse a { $address }?
calendar-subscribe = Suscribirse
calendar-subscribed = Suscrito
calendar-find = Buscar
calendar-find-what = Eventos y tareas
calendar-find-found = Encontrado
calendar-find-none = No se ha encontrado nada
calendar-find-failed = No se pudo buscar
calendar-imported =
    { $count ->
        [one] { $count } evento añadido
       *[other] { $count } eventos añadidos
    }
calendar-sidebar-width = Ancho de la barra lateral
calendar-pick-day = Día
calendar-mail-failed = Correo no responde
