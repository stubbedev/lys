### lysctl compositor

compositor-summary = El compositor lys-wm: su configuración, sus atajos y sus acciones
compositor-none = ninguno
compositor-label-binary = Ejecutable
compositor-label-protocol = Protocolo
compositor-label-config-problems = Problemas de configuración
compositor-label-submap = Submapa
compositor-label-overview = Vista general
compositor-label-reduced-motion = Movimiento reducido
compositor-label-cast = Transmisión de pantalla dinámica
compositor-label-problem = Problema
compositor-label-chord = Combinación
compositor-label-action = Acción
compositor-label-flags = Opciones
compositor-label-surface = Superficie
compositor-label-layer = Capa
compositor-label-keyboard = Teclado
compositor-label-upgraded = Actualizado
compositor-label-process = Proceso
compositor-label-clients = Clientes
compositor-label-windows = Ventanas
compositor-error-events-limited = los eventos informan de todas las ventanas, y a algunas no se puede acceder

## status
compositor-status = Mostrar el estado del compositor

## binary
compositor-binary = Mostrar la ruta del lys-wm que ejecuta la sesión

## reload
compositor-reload = Volver a leer la configuración y listar lo que no se aplicó
compositor-reload-help = Una configuración que no se puede leer se rechaza, y la actual se mantiene.

## problems
compositor-problems = Listar lo que la última carga de la configuración no aplicó
compositor-problems-empty = La configuración se ha aplicado por completo.
compositor-problems-refused = La configuración se rechazó y se mantiene la anterior.

## dismiss-notice
compositor-dismiss-notice = Ocultar el aviso en pantalla sobre la configuración o una actualización fallida

## dispatch
compositor-dispatch = Ejecutar acciones por su nombre, como hace un atajo de teclado
compositor-dispatch-help = Cada ACTION es una acción con sus argumentos, entre comillas. Se ejecutan en orden y de una vez, y se detienen en la primera que falle. https://stubbedev.github.io/lys/wm/actions las enumera; la mayoría tiene un comando propio en window, workspace, output e input.
compositor-dispatch-action = El nombre de una acción, seguido de sus argumentos
compositor-dispatch-example-1 = abrir un terminal desde el compositor
compositor-dispatch-example-2 = abrir uno en el área de trabajo 3
compositor-dispatch-example-3 = mostrar lo que cada fotograma vuelve a dibujar

## watch
compositor-watch = Mostrar lo que ocurre hasta que lys-wm termine
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc describe los eventos.
compositor-watch-event = Los eventos que mostrar; si se omite, todos
compositor-watch-snapshot = Mostrar primero los eventos que construyen el estado actual
compositor-watch-example-1 = mostrar cada evento, un objeto JSON por línea
compositor-watch-example-2 = mostrar el submapa ahora y cada vez que cambie

## binds
compositor-binds = Listar los atajos de teclado
compositor-binds-empty = La configuración no asigna ninguna tecla.

## submap
compositor-submap = Mostrar o elegir el submapa cuyos atajos están en vigor
compositor-submap-default = Los atajos predeterminados están en vigor.
compositor-submap-submap = El nombre del submapa, o { $reset } para los atajos predeterminados
compositor-submap-example-1 = cambiar a los atajos del submapa resize
compositor-submap-example-2 = volver a los atajos predeterminados

## layers
compositor-layers = Listar las barras, los paneles y los fondos de pantalla
compositor-layers-empty = No hay superficies de capa.

## overview
compositor-overview = Mostrar si la vista general está abierta, o abrirla y cerrarla
compositor-overview-state = Abrirla, cerrarla o alternar entre ambas
compositor-overview-of = Las ventanas que mostrar: las del área de trabajo, la salida o la aplicación enfocada
compositor-overview-example-1 = abrir la vista general, o cerrarla
compositor-overview-example-2 = mostrar todas las ventanas de la aplicación enfocada

## show-desktop
compositor-show-desktop = Apartar las ventanas para llegar al escritorio, o devolverlas
compositor-show-desktop-state = Apartarlas, devolverlas o cambiar entre ambas
compositor-show-desktop-all = En todas las salidas en lugar de solo la que está bajo el puntero

## cast
compositor-cast = Mostrar lo que muestran las transmisiones de pantalla dinámicas
compositor-cast-help = Los comandos cast de window y output las dirigen a uno.
compositor-cast-window = ventana { $window }
compositor-cast-output = salida { $output }
compositor-cast-nothing = nada

## stop-cast
compositor-stop-cast = No mostrar nada en las transmisiones de pantalla dinámicas

## upgrade
compositor-upgrade = Pasar la sesión a otro lys-wm, conservando sus ventanas
compositor-upgrade-help = Se rechaza, y la sesión queda como estaba, si no se puede conservar un cliente.
compositor-upgrade-binary = La ruta del nuevo lys-wm
compositor-upgrade-notice = Mostrar un rechazo o un fallo en todas las salidas hasta que se descarte
compositor-upgrade-example-1 = pasar al lys-wm instalado
compositor-upgrade-unchanged = no, ya ejecuta ese archivo

## exit
compositor-exit = Terminar la sesión
compositor-exit-confirm = ¿Terminar la sesión y cerrar todas las ventanas?
