### lysctl calendar

calendar-summary = Los eventos de los calendarios, y sus llamadas
calendar-service = el servicio de calendario
calendar-param-event = El nombre o el uid de un evento
calendar-label-calendar = Calendario
calendar-label-when = Cuándo
calendar-label-event = Evento
calendar-label-location = Lugar
calendar-label-call = Llamada
calendar-label-link = Enlace
calendar-label-attendees = Asistentes
calendar-nothing = nada en los próximos { $days } días
calendar-error-no-calendar = ningún calendario se llama { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } calendarios se llaman { $name }; nombre uno de ellos por su id
    }
calendar-error-no-event = ningún evento de los próximos { $days } días se llama { $name }
calendar-error-no-call = ningún evento de los próximos { $days } días tiene llamada
calendar-error-no-call-called = ningún evento con llamada de los próximos { $days } días se llama { $name }
calendar-error-not-time = { $value } no es una hora como 2026-03-04, today o 2026-03-04T15:30
calendar-param-calendar = El nombre o el id de un calendario
calendar-label-from = Guardado en
calendar-error-no-usual = no hay calendario para algo nuevo; nombre uno
calendar-error-one-place = un calendario está en un solo lugar: indique una carpeta, una dirección o una cuenta
calendar-param-times = Qué veces de un evento periódico: esta, esta y las siguientes, o todas

## list
calendar-list = Listar los calendarios
calendar-list-help = Un calendario lo guarda solo lys-calendar, o está en una carpeta de archivos .ics, en una dirección de la web o en el servidor de una cuenta.
calendar-list-empty = No hay ningún calendario configurado.

## events
calendar-events = Listar los eventos de la próxima semana, o de otros días
calendar-events-help = Una hora es un día como 2026-03-04, today, tomorrow o yesterday, o un minuto como 2026-03-04T15:30. Se lista cada repetición de un evento periódico.
calendar-events-example-1 = listar los eventos de hoy
calendar-events-example-2 = listar un mes de un calendario
calendar-events-from = Cuándo empezar; ahora si no se indica
calendar-events-until = Cuándo terminar, tras el día entero si es un día; una semana después del comienzo si no se indica
calendar-events-calendar = El nombre del único calendario que listar
calendar-events-empty = No hay eventos.

## show
calendar-show = Mostrar completo un evento de los próximos { $days } días
calendar-show-help = De un evento periódico muestra la primera repetición que no ha pasado.

## next
calendar-next = Mostrar el evento que empieza a continuación
calendar-next-help = Se omiten los eventos que duran días enteros.

## join
calendar-join = Abrir la llamada del evento en curso o del siguiente
calendar-join-help = Encuentra los enlaces de Google Meet, Microsoft Teams, Zoom y Jitsi Meet en un evento.
calendar-join-event = El nombre o el uid de un evento con llamada

## watch
calendar-watch = Mostrar el evento que empieza a continuación, ahora y cuando sea otro

## search
calendar-search = Buscar eventos por sus palabras
calendar-search-help = Las palabras se encuentran por su comienzo. De un evento periódico se muestra la próxima vez.
calendar-search-words = Las palabras que buscar
calendar-search-empty = Ningún evento tiene estas palabras.

## add
calendar-add = Añadir un calendario
calendar-add-help = Sin carpeta, dirección ni cuenta, el calendario se guarda solo en este equipo.
calendar-add-example-1 = mostrar una carpeta de archivos .ics y escribir en ella
calendar-add-example-2 = mostrar un calendario de la web
calendar-add-name = Cómo llamar al calendario
calendar-add-folder = La carpeta de archivos .ics que mostrar
calendar-add-url = La dirección de la web de la que leer el calendario
calendar-add-account = La cuenta en la que crear el calendario, por su id

## remove
calendar-remove = Quitar un calendario
calendar-remove-help = Un calendario guardado en este equipo se elimina con sus eventos, y uno de una cuenta también en su servidor. Una carpeta y una dirección quedan como están.
calendar-remove-confirm = ¿Quitar el calendario { $name }?
calendar-remove-originals = Eliminar también los originales de las tareas que se le asignaron en un documento o un chat, que no se pueden recuperar
calendar-remove-originals-confirm = ¿Quitar el calendario { $name } y eliminar los originales en documentos y chats de las tareas que se le asignaron? Esos no se pueden recuperar.
calendar-removed = Quitado

## sync
calendar-sync = Sincronizar los calendarios ahora

## new
calendar-create = Añadir un evento con palabras
calendar-create-help = Se entienden un día, una hora, un lugar y cómo se repite. No se invita a nadie.
calendar-create-example = añadir una comida el viernes
calendar-create-words = Qué, cuándo y dónde
calendar-create-calendar = El calendario al que añadirlo; el habitual si no se indica

## edit
calendar-edit = Cambiar un evento de los próximos { $days } días
calendar-edit-help = Solo cambia lo que se indica. Las palabras se leen como las de un evento nuevo: un día, una hora, un lugar y cómo se repite cambian eso, y el resto es su nuevo nombre. En otro día conserva su hora, y dura lo mismo que antes. De un evento periódico cambia solo la próxima vez, salvo que se indiquen otras.
calendar-edit-example-1 = pasar un almuerzo y los siguientes al viernes a la una
calendar-edit-example-2 = dejar un evento sin lugar, en otro calendario
calendar-edit-words = Qué debe ser otro: un nombre nuevo, un día, una hora, un lugar
calendar-edit-calendar = El calendario al que moverlo, con todas sus veces
calendar-edit-tell = A quién decir el cambio; no a nadie donde el servidor del calendario avisa a los invitados por sí mismo
calendar-error-one-time = cómo se repite no se cambia para una sola vez: indique { $flag } later o all

## answer
calendar-answer = Responder a una invitación
calendar-answer-help = Se avisa por correo a quien organiza.
calendar-answer-reply = Qué responder
calendar-answer-comment = Qué decir a quien organiza

## delete
calendar-delete = Eliminar un evento de los próximos { $days } días
calendar-delete-help = De un evento periódico se elimina solo la próxima vez, salvo que se indiquen otras.
calendar-delete-tell = A quién decir que el evento se cancela; no a nadie donde el servidor del calendario avisa a los invitados por sí mismo
calendar-delete-confirm = ¿Eliminar { $name }?

## problems
calendar-label-problem = Problema
calendar-label-reason = Motivo
calendar-problems = Listar los cambios que no se completaron
calendar-problems-help = Un servidor puede rechazar un cambio, y un mensaje a los invitados puede fallar. Se listan tanto eventos como tareas.
calendar-problems-empty = Todos los cambios se completaron.
calendar-problem-refused = El servidor no aceptó este cambio.
calendar-problem-unsent = No se pudo enviar el mensaje sobre esto.
calendar-problem-copied = Esto se cambió en dos sitios, y se conservan los dos.
calendar-problem-revived = Esto se eliminó en otro sitio después de cambiarlo aquí, y ha vuelto.
calendar-problem-restored = Esto se cambió en otro sitio después de eliminarlo aquí, y ha vuelto.

## settle
calendar-settle = Resolver un cambio que no se completó
calendar-settle-help = El evento o la tarea queda como en el servidor cuando se descarta su cambio, y un mensaje no se envía.
calendar-settle-problem = El nombre del evento o de la tarea, o el id del problema
calendar-settle-how = Qué hacer: enviarlo de nuevo o descartarlo
calendar-error-no-problem = ningún cambio de { $name } espera a resolverse
calendar-error-several-problems =
    { $count ->
       *[other] { $count } cambios de { $name } no se completaron; indique uno por su id
    }
calendar-error-no-retry = no hay nada que enviar de nuevo de { $name }; descártelo
