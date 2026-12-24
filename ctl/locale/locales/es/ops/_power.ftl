### lysctl power

power-summary = El perfil de energía, la batería, el consumo, la suspensión y la energía de los dispositivos
power-service = el servicio de energía
power-off = desactivado
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, llena a las { $time }
power-health-capacity = { $percent }, { $full } de { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } ciclo
   *[other] { $count } ciclos
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Carga
power-label-next-unplug = Próxima desconexión
power-label-health = Salud de la batería
power-label-energy = Energía
power-label-paused = En pausa
power-label-last-sleep = Última suspensión
power-label-limit = Límite
power-label-resumes-under = Reanuda por debajo de
power-label-full-by = Llena a las
power-label-dock = Base
power-label-power = Potencia
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Activaciones/s
power-label-impact = Impacto
power-label-unit = Unidad
power-label-scope = Ámbito
power-label-error = Error
power-label-slept = Suspendido
power-label-for = Duración
power-label-depth = Profundidad
power-label-deepest = Estado más profundo
power-label-drain = Consumo
power-label-woken-by = Despertado por
power-label-kept-shallow-by = Mantenido ligero por
power-label-hibernated = Hibernado
power-label-policy = Política
power-label-left-to = Cedido a
power-label-setting = Ajuste
power-label-value = Valor
power-label-why = Motivo
power-label-usb-policy = Política USB
power-label-product = Producto
power-label-wakes-from = Despierta de
power-label-stands-for = Representa
power-error-without = en este equipo funciona sin { $part }
power-error-measure = medir durante { $time }

## status
power-status = Mostrar el perfil, la batería, la potencia consumida, lo que está en pausa y la última suspensión
power-status-help = Una parte sin la que funciona lys-power, como en un equipo sin ese hardware, aparece desactivada. La próxima desconexión es la que predicen para hoy las desconexiones registradas a esta hora de la semana.

## profile
power-profile = Mostrar o cambiar el perfil de energía
power-profile-help = Sin PROFILE se muestra el activo.
power-profile-profile = El perfil al que cambiar
power-profile-example-1 = pasar al siguiente, del más ahorrador al más rápido

## limit
power-limit = Mostrar o establecer la carga en la que se detiene la batería
power-limit-help = Sin PERCENT se muestra el límite, con el motivo por el que la batería se mantiene o se carga por completo. Un límite de 100 no retiene nada.
power-limit-percent = La carga en la que detenerse, en porcentaje

## full
power-full = Cargar al 100 % hasta la próxima desconexión

## energy
power-energy = Mostrar la energía que usa cada aplicación, la que más consume primero
power-energy-help = Con batería, lys-power mide todo el tiempo y responde al instante. Si no, empieza a medir, y la respuesta espera hasta haber cubierto el tiempo pedido.
power-energy-for = El tiempo mínimo de medición, hasta { $longest }
power-energy-empty = Ninguna aplicación estuvo ocupada.
power-error-measure-time = { $time } no es un tiempo de medición válido, que es como máximo { $longest }

## paused
power-paused = Listar las unidades en segundo plano elegidas para pausarse con batería, y cuáles están en pausa
power-paused-empty = No hay unidades elegidas para pausarse.

## resume
power-resume = Reanudar las unidades en pausa hasta la próxima desconexión

## sleeps
power-sleeps = Mostrar cómo fueron las últimas suspensiones, la más reciente primero
power-sleeps-help = Cada una con su profundidad, lo que consumió de la batería, lo que la mantuvo ligera y lo que la despertó.
power-sleeps-empty = Todavía no se ha medido ninguna suspensión.

## devices
power-devices = Mostrar el ajuste que apaga cada dispositivo inactivo, y por qué se gestiona o se deja en paz
power-devices-help = Un valor que lys-power aún tiene que establecer se muestra con el valor al que va a pasar. Mientras funcione otro gestor de energía, todos los ajustes se le dejan a él.
power-devices-empty = Ningún dispositivo tiene un ajuste de energía.

## wakers
power-wakers = Listar los dispositivos que pueden despertar el equipo
power-wakers-help = Con la política USB battery, los dispositivos USB extraíbles pierden esa capacidad mientras se usa la batería; con keep, todos los dispositivos la conservan.
power-wakers-empty = Ningún dispositivo puede despertar el equipo.
