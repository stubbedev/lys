### lysctl output

output-summary = Las salidas: su foco, su encendido, su luz y lo que muestran
output-service-brightness = el servicio de brillo
output-service-auto-brightness = el brillo automático
output-service-night-light = la luz nocturna
output-empty = No hay salidas.
output-until-reload = Esto dura hasta que lys-wm vuelva a leer su configuración.
output-when-enabled = Una salida desactivada lo aplica cuando se activa.
output-param-name = El nombre de la salida
output-param-or-focused = El nombre de la salida; si se omite, la enfocada
output-param-or-all = El nombre de la salida; si se omite, todas
output-param-toward = La salida: { ctl-toward-output }
output-label-mode = Modo
output-label-scale = Escala
output-label-position = Posición
output-label-rotation = Rotación
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Error del shader
output-label-frames = Fotogramas
output-is-primary = principal
output-mirrors = refleja { $output }
output-disabled = desactivada
output-preferred = preferido
output-not-supported = no compatible
output-error-scale = { $value } no es una escala mayor que 0
output-error-zoom = { $value } no es in, out, reset ni un factor
output-error-not-dimmable = ninguna salida regulable se llama { $name }
output-error-focus-unknown = no se sabe qué salida tiene el foco; indique una

## list
output-list = Listar las salidas y marcar la enfocada

## show
output-show = Mostrar una salida

## focus
output-focus = Enfocar una salida y la ventana enfocada en ella

## power
output-power = Encender o apagar las salidas
output-power-help = Una salida apagada conserva sus ventanas, y solo este comando la vuelve a encender.
output-power-state = Encenderlas, apagarlas o cambiar al otro estado
output-power-example-1 = apagar todas las salidas
output-power-example-2 = apagar una, o volver a encenderla

## modes
output-modes = Listar los modos que pueden mostrar las salidas y marcar los actuales
output-modes-help = También lista las salidas desactivadas.

## mode
output-mode = Establecer el tamaño y la frecuencia de actualización de una salida
output-mode-help = modes lista lo que puede mostrar una salida. { output-when-enabled } { output-until-reload }
output-mode-mode = Su tamaño en píxeles y, tras una @, su frecuencia de actualización en hercios; si se omite, la más rápida
output-mode-example-1 = mostrar ese tamaño a 144 hercios
output-mode-example-2 = mostrar ese tamaño tan rápido como pueda la salida

## scale
output-scale = Establecer a qué tamaño dibuja una salida
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Cuántas veces el tamaño de sus píxeles, de 0.25 a 10
output-scale-example-1 = dibujar una vez y media más grande

## rotate
output-rotate = Girar o voltear lo que muestra una salida
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = Cuánto se gira en sentido antihorario, en grados; una volteada, tras reflejarla de izquierda a derecha
output-rotate-example-1 = mostrarlo en un monitor colocado en vertical

## enable
output-enable = Devolver una salida desactivada a la disposición

## disable
output-disable = Sacar una salida de la disposición
output-disable-help = Sus áreas de trabajo pasan a otra salida, algo que power off no hace. La última salida que muestra el escritorio se mantiene. { output-until-reload }

## primary
output-primary = Hacer que una salida sea la principal

## clear-primary
output-clear-primary = No dejar ninguna salida como principal

## mirror
output-mirror = Hacer que una salida muestre lo mismo que otra
output-mirror-shown = El nombre de la salida que muestra
output-mirror-example-1 = mostrar la pantalla del portátil en el proyector

## unmirror
output-unmirror = Devolver sus propias áreas de trabajo a una salida que refleja otra

## create
output-create = Añadir una salida virtual y mostrar su nombre
output-create-mode = Su tamaño en píxeles y, tras una @, su frecuencia de actualización en hercios si no es 60
output-create-name = Su nombre; si se omite, lo elige lys-wm
output-create-scale = Su escala; si se omite, la de la configuración
output-create-example-1 = añadir una salida para compartir o retransmitir
output-create-example-2 = añadir una para una tableta

## remove
output-remove = Quitar una salida virtual
output-remove-help = Sus áreas de trabajo pasan a otra salida, como al desconectar un cable.

## zoom
output-zoom = Ampliar la salida bajo el puntero
output-zoom-to = in, out, reset o un factor de 1 a 16
output-zoom-example-1 = ampliar la mitad más, alrededor del puntero
output-zoom-example-2 = ampliar tres veces
output-zoom-example-3 = volver a mostrarlo todo

## cast
output-cast = Mostrar una salida en las transmisiones de pantalla dinámicas
output-cast-help = Una transmisión de pantalla dinámica continúa sin interrupción cuando se dirige a otra cosa.

## frames
output-frames = Contar los fotogramas que ha mostrado cada salida

## brightness
output-brightness = Mostrar o establecer el brillo de una salida
output-brightness-help = Sin LEVEL se muestra el brillo. Un cambio se detiene en el nivel más bajo que permite la configuración de lys-shell, y se muestra el nivel alcanzado.
output-brightness-level = El nivel de 0 a 100, o un paso como +5 o -10
output-brightness-example-1 = poner la salida enfocada al 50%
output-brightness-example-2 = subirlo 10 puntos
output-brightness-example-3 = bajar otra 10 puntos

## resume-auto-brightness
output-resume-auto-brightness = Dejar que la luz de la habitación vuelva a fijar el brillo
output-resume-auto-brightness-help = El brillo automático se pausa cuando el brillo se cambia a mano.

## night-light
output-night-light = Mostrar o establecer si las salidas muestran colores más cálidos por la noche
output-night-light-help = Sin STATE se muestra, junto con la temperatura de color mientras está activada. Un horario la vuelve a activar o desactivar en su próximo cambio.
output-night-light-state = Activarla, desactivarla o alternar entre ambas
output-night-light-example-1 = activarla, o desactivarla si está activada

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Mostrar una temperatura de color durante { $seconds } segundo
   *[other] Mostrar una temperatura de color durante { $seconds } segundos
}
output-preview-night-light-help = Después, las salidas muestran lo que mostraban antes, la luz nocturna si está activada.
output-preview-night-light-kelvin = La temperatura de color, de { $warmest }, la más cálida, a { $coolest }
output-preview-night-light-example-1 = ver lo cálidos que son 3000 kelvin
