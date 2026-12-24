### lysctl wm

wm-summary = El compositor lys-wm: su configuración, sus atajos y sus acciones
wm-none = ninguno
wm-label-binary = Ejecutable
wm-label-protocol = Protocolo
wm-label-config-problems = Problemas de configuración
wm-label-submap = Submapa
wm-label-overview = Vista general
wm-label-reduced-motion = Movimiento reducido
wm-label-cast = Transmisión de pantalla dinámica
wm-label-problem = Problema
wm-label-chord = Combinación
wm-label-action = Acción
wm-label-flags = Opciones
wm-label-surface = Superficie
wm-label-layer = Capa
wm-label-keyboard = Teclado
wm-label-upgraded = Actualizado
wm-label-process = Proceso
wm-label-clients = Clientes
wm-label-windows = Ventanas
wm-error-events-limited = los eventos informan de todas las ventanas, y a algunas no se puede acceder

## status
wm-status = Mostrar el estado del compositor

## binary
wm-binary = Mostrar la ruta del lys-wm que ejecuta la sesión

## reload
wm-reload = Volver a leer la configuración y listar lo que no se aplicó
wm-reload-help = Una configuración que no se puede leer se rechaza, y la actual se mantiene.

## problems
wm-problems = Listar lo que la última carga de la configuración no aplicó
wm-problems-empty = La configuración se ha aplicado por completo.
wm-problems-refused = La configuración se rechazó y se mantiene la anterior.

## dismiss-notice
wm-dismiss-notice = Ocultar el aviso en pantalla sobre la configuración o una actualización fallida

## dispatch
wm-dispatch = Ejecutar acciones por su nombre, como hace un atajo de teclado
wm-dispatch-help = Cada ACTION es una acción con sus argumentos, entre comillas. Se ejecutan en orden y de una vez, y se detienen en la primera que falle. https://stubbedev.github.io/lys/wm/actions las enumera; la mayoría tiene un comando propio en window, workspace, output e input.
wm-dispatch-action = El nombre de una acción, seguido de sus argumentos
wm-dispatch-example-1 = abrir un terminal desde el compositor
wm-dispatch-example-2 = abrir uno en el área de trabajo 3
wm-dispatch-example-3 = mostrar lo que cada fotograma vuelve a dibujar

## watch
wm-watch = Mostrar lo que ocurre hasta que lys-wm termine
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc describe los eventos.
wm-watch-event = Los eventos que mostrar; si se omite, todos
wm-watch-snapshot = Mostrar primero los eventos que construyen el estado actual
wm-watch-example-1 = mostrar cada evento, un objeto JSON por línea
wm-watch-example-2 = mostrar el submapa ahora y cada vez que cambie

## binds
wm-binds = Listar los atajos de teclado
wm-binds-empty = La configuración no asigna ninguna tecla.

## submap
wm-submap = Mostrar o elegir el submapa cuyos atajos están en vigor
wm-submap-default = Los atajos predeterminados están en vigor.
wm-submap-submap = El nombre del submapa, o { $reset } para los atajos predeterminados
wm-submap-example-1 = cambiar a los atajos del submapa resize
wm-submap-example-2 = volver a los atajos predeterminados

## layers
wm-layers = Listar las barras, los paneles y los fondos de pantalla
wm-layers-empty = No hay superficies de capa.

## overview
wm-overview = Mostrar si la vista general está abierta, o abrirla y cerrarla
wm-overview-state = Abrirla, cerrarla o alternar entre ambas
wm-overview-of = Las ventanas que mostrar: las del área de trabajo, la salida o la aplicación enfocada
wm-overview-example-1 = abrir la vista general, o cerrarla
wm-overview-example-2 = mostrar todas las ventanas de la aplicación enfocada

## show-desktop
wm-show-desktop = Apartar las ventanas para llegar al escritorio, o devolverlas
wm-show-desktop-state = Apartarlas, devolverlas o cambiar entre ambas
wm-show-desktop-all = En todas las salidas en lugar de solo la que está bajo el puntero

## cast
wm-cast = Mostrar lo que muestran las transmisiones de pantalla dinámicas
wm-cast-help = Los comandos cast de window y output las dirigen a uno.
wm-cast-window = ventana { $window }
wm-cast-output = salida { $output }
wm-cast-nothing = nada

## stop-cast
wm-stop-cast = No mostrar nada en las transmisiones de pantalla dinámicas

## upgrade
wm-upgrade = Pasar la sesión a otro lys-wm, conservando sus ventanas
wm-upgrade-help = Se rechaza, y la sesión queda como estaba, si no se puede conservar un cliente.
wm-upgrade-binary = La ruta del nuevo lys-wm
wm-upgrade-notice = Mostrar un rechazo o un fallo en todas las salidas hasta que se descarte
wm-upgrade-example-1 = pasar al lys-wm instalado
wm-upgrade-unchanged = no, ya ejecuta ese archivo

## exit
wm-exit = Terminar la sesión
wm-exit-confirm = ¿Terminar la sesión y cerrar todas las ventanas?
