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
       *[other] { $count } calendarios se llaman { $name }; nombre uno de ellos por su carpeta
    }
calendar-error-no-event = ningún evento de los próximos { $days } días se llama { $name }
calendar-error-no-call = ningún evento de los próximos { $days } días tiene llamada
calendar-error-no-call-called = ningún evento con llamada de los próximos { $days } días se llama { $name }
calendar-error-not-time = { $value } no es una hora como 2026-03-04, today o 2026-03-04T15:30

## list
calendar-list = Listar los calendarios
calendar-list-help = Los calendarios son carpetas de archivos .ics, que llenan vdirsyncer y otros. Los ajustes del reloj dicen cuáles muestra el escritorio.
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
