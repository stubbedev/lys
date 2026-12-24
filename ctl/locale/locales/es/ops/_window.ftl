### lysctl window

window-summary = Las ventanas: su foco, su lugar y cómo se muestra cada una
window-param-window = El ID de la ventana; si se omite, la que tiene el foco
window-param-id = El ID de la ventana
window-param-scratchpad = El nombre del scratchpad
window-param-workspace = El área de trabajo
window-state-unresponsive = no responde
window-state-urgent = urgente
window-state-floating = flotante
window-state-fullscreen = pantalla completa
window-state-maximized = maximizada
window-state-pinned = fijada
window-state-minimized = minimizada
window-state-swallowed = absorbida
window-label-position = Posición
window-label-process = Proceso
window-subject = ventana { $window } de { $app }, { $title }
window-error-no-window = no hay ninguna ventana { $window }
window-error-not-target = { $value } no es ni el ID de una ventana ni un destino
window-state-help = Sin STATE se muestra el estado.
window-state-state = Activarlo, desactivarlo o alternar entre ambos
window-on-scrolling = Sirve para un área de trabajo con desplazamiento.

## list
window-list = Listar las ventanas, las más antiguas primero, y marcar la que tiene el foco
window-list-empty = No hay ventanas.

## show
window-show = Mostrar una ventana

## pick
window-pick = Esperar un clic en una ventana y mostrar su ID
window-pick-help = Escape cancela.

## icon
window-icon = Mostrar el icono que se dio una ventana, en PNG
window-icon-example-1 = guardar el icono de la ventana 7
window-icon-size = El lado en píxeles que se desea: se muestra la imagen más cercana

## focus
window-focus = Dar el foco a una ventana
window-focus-help = Una ventana de otra área de trabajo se muestra allí, y una minimizada vuelve. Además de un ID, WINDOW puede ser left, right, up o down, last para la ventana que tuvo el foco antes, urgent para una que pide atención, floating o tiled para las ventanas de ese tipo en el área de trabajo, o parent y child para el grupo que rodea la ventana con el foco y la vuelta.
window-focus-example-1 = dar el foco a la ventana 7
window-focus-example-2 = dar el foco a la ventana de la izquierda
window-focus-example-3 = volver a la ventana que tuvo el foco antes
window-focus-window = El ID de la ventana, o dónde está
window-focus-left = la ventana de la izquierda
window-focus-right = la ventana de la derecha
window-focus-up = la ventana de arriba
window-focus-down = la ventana de abajo
window-focus-last = la ventana que tuvo el foco antes
window-focus-urgent = la ventana que pide atención
window-focus-floating = las ventanas flotantes
window-focus-tiled = las ventanas en mosaico
window-focus-parent = el grupo que rodea la ventana con el foco
window-focus-child = volver a bajar desde un grupo

## close
window-close = Pedir a una ventana que se cierre

## minimize
window-minimize = Ocultar una ventana con sus diálogos

## restore
window-restore = Recuperar una ventana minimizada y darle el foco
window-restore-window = El ID de la ventana; si se omite, la última minimizada

## summon
window-summon = Traer aquí la ventana de una aplicación y darle el foco, o iniciar la aplicación
window-summon-example-1 = traer un terminal a esta área de trabajo, o abrir uno
window-summon-app = Una expresión regular sin espacios con la que coincide el ID de la aplicación
window-summon-command = La orden de shell que se ejecuta si no hay tal ventana

## float
window-float = Mostrar o establecer si una ventana flota

## fullscreen
window-fullscreen = Mostrar o establecer si una ventana cubre su salida
window-fullscreen-example-1 = poner la ventana a pantalla completa, o quitarla
window-fullscreen-example-2 = dejar que un reproductor de vídeo llene su mosaico
window-fullscreen-fake = Dejar la ventana donde está y solo decirle que está a pantalla completa

## maximize
window-maximize = Mostrar o establecer si una ventana llena el área utilizable
window-maximize-help = { window-state-help } Una ventana maximizada deja las barras a la vista.

## pin
window-pin = Mostrar o establecer si una ventana permanece en todas las áreas de trabajo
window-pin-help = { window-state-help } Una ventana en mosaico pasa antes a flotar.

## swallow
window-swallow = Mostrar o establecer si una ventana oculta su terminal
window-swallow-help = { window-state-help } Está activado para una ventana que se muestra en lugar del terminal desde el que se inició.

## move
window-move = Mover una ventana
window-move-help = En el borde de su área de trabajo la ventana pasa a la salida vecina. Out la saca de su grupo.
window-move-way = Hacia dónde, o fuera de su grupo

## swap
window-swap = Intercambiar una ventana con su vecina
window-swap-help = Cada lugar conserva su tamaño.
window-swap-direction = Hacia dónde

## resize
window-resize = Agrandar o encoger una ventana
window-resize-example-1 = hacerla 40 píxeles más ancha y 20 más baja
window-resize-width = Los píxeles que se suman a su anchura
window-resize-height = Los píxeles que se suman a su altura

## place
window-place = Hacer flotar una ventana sobre una parte de la pantalla
window-place-help = Restore devuelve la ventana a donde estaba antes, flotante o en mosaico.
window-place-position = La parte del área utilizable

## move-to-workspace
window-move-to-workspace = Mover una ventana a un área de trabajo
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = enviar la ventana al área de trabajo 3
window-move-to-workspace-example-2 = llevarla a un área de trabajo nueva
window-move-to-workspace-follow = Mostrar esa área de trabajo, con el foco en la ventana

## move-to-output
window-move-to-output = Mover una ventana a una salida y darle allí el foco
window-move-to-output-output = La salida: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Mover una ventana a un scratchpad

## group
window-group = Envolver una ventana en un grupo nuevo
window-group-layout = Cómo dispone el grupo sus ventanas
window-group-ephemeral = Disolver el grupo cuando quede una sola ventana

## regroup
window-regroup = Cambiar la disposición del grupo de una ventana
window-regroup-help = Toggle-tabs alterna entre pestañas y la división anterior, opposite entre las dos divisiones.
window-regroup-layout = La nueva disposición

## tab
window-tab = Mostrar una pestaña del grupo de pestañas más cercano a la ventana con el foco
window-tab-tab = El número de la pestaña desde 1, next o prev
window-tab-wrap = Seguir por el otro extremo tras la última pestaña

## lock-tabs
window-lock-tabs = Impedir que entren ventanas nuevas en el grupo de pestañas más cercano a una ventana
window-lock-tabs-state = Bloquear el grupo, desbloquearlo o alternar entre ambos

## equalize
window-equalize = Repartir por igual el espacio entre las ventanas del grupo de una ventana
window-equalize-all = Hacerlo con cada grupo del área de trabajo

## consume
window-consume = Mover una ventana a la columna de al lado
window-consume-help = { window-on-scrolling }
window-consume-side = El lado en el que está la columna

## expel
window-expel = Sacar una ventana a una columna propia
window-expel-help = { window-on-scrolling }

## center
window-center = Desplazar la columna de una ventana al centro de la salida
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Establecer la anchura de la columna de una ventana
window-column-width-help = WIDTH es una parte de la salida como 50%, píxeles como 800px, cualquiera de ellos con + o - para cambiarla en esa cantidad, o next y prev para los valores predefinidos de la configuración. { window-on-scrolling }
window-column-width-example-1 = ocupar la mitad de la salida
window-column-width-example-2 = ocupar una décima parte más
window-column-width-example-3 = pasar al siguiente valor predefinido
window-column-width-width = La anchura, o el cambio

## column-layout
window-column-layout = Mostrar las ventanas de la columna de una ventana apiladas o en pestañas
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = Cómo mostrarlas

## set
window-set = Dar a una ventana una regla propia hasta que se cierre
window-set-help = KEY y VALUE son los de una regla de ventana de la configuración de lys-wm, y prevalecen sobre todas las reglas de allí.
window-set-example-1 = hacer que la ventana 7 sea translúcida
window-set-example-2 = darle un borde rojo
window-set-key = La clave de la regla
window-set-value = Su valor, como en el archivo de configuración

## cast
window-cast = Mostrar una ventana en las retransmisiones de pantalla dinámicas
window-cast-help = Una retransmisión de pantalla dinámica continúa sin interrupción cuando se dirige a otra cosa.
