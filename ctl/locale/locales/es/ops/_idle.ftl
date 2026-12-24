### lysctl idle

idle-summary = Mantener el escritorio activo mientras nadie lo usa
idle-service = la inhibición de inactividad
idle-forever = indefinidamente
idle-until-off = hasta que se desactive
idle-param-duration = Cuánto tiempo, como 90, 30m, 1h30m o { $forever }; si se omite, la duración guardada. Un número solo indica minutos
idle-label-kept-awake = Mantenido activo
idle-label-ends = Termina
idle-label-remaining = Restante
idle-label-duration = Duración
idle-label-apps = Aplicaciones
idle-label-reason = Motivo
idle-error-length = { $value } no es una duración como 90, 30m o 1h30m ni { $forever }

## status
idle-status = Mostrar si el escritorio se mantiene activo, durante cuánto tiempo y por qué aplicaciones

## on
idle-on = Mantener el escritorio activo
idle-on-help = Las pantallas no se atenúan, la sesión no se bloquea y el equipo no se suspende por falta de uso. Si ya está activado, el tiempo vuelve a empezar.
idle-on-example-1 = mantenerlo activo durante hora y media
idle-on-example-2 = mantenerlo activo hasta que se desactive

## off
idle-off = Dejar de mantener el escritorio activo
idle-off-help = Una aplicación que lo mantiene activo sigue haciéndolo.

## toggle
idle-toggle = Mantener el escritorio activo, o dejar de hacerlo si ya lo está

## duration
idle-duration = Mostrar o establecer cuánto tiempo se mantiene activo el escritorio por defecto
idle-duration-help = Sin DURATION se muestra. Cambiarla mientras el escritorio se mantiene activo hace que el tiempo vuelva a empezar.
idle-duration-duration = La nueva duración, como 90, 30m, 1h30m o { $forever }; un número solo indica minutos
idle-duration-example-1 = mantenerlo activo 45 minutos a partir de ahora

## holds
idle-holds = Listar las aplicaciones que mantienen activo el escritorio y por qué
idle-holds-empty = Ninguna aplicación mantiene activo el escritorio.

## watch
idle-watch = Mostrar qué mantiene activo el escritorio ahora y cada vez que cambie
