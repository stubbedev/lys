### lysctl input

input-summary = Los dispositivos de entrada, la distribución del teclado y las teclas de bloqueo
input-label-number = Número
input-label-caps-lock = Bloq Mayús
input-label-num-lock = Bloq Num
input-label-scroll-lock = Bloq Despl
input-error-no-active-layout = el teclado no tiene ninguna distribución activa
input-error-no-layout = ninguna distribución se llama { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } distribuciones se llaman { $name }; indique una por su número
    }
input-error-delay = { $value } no es { $off } ni un tiempo de 0ms a { $longest }ms

## list
input-list = Listar los dispositivos de entrada
input-list-empty = No hay dispositivos de entrada.

## layouts
input-layouts = Listar las distribuciones del teclado y marcar la activa
input-layouts-empty = El teclado no tiene ninguna distribución.

## layout
input-layout = Mostrar o elegir la distribución del teclado
input-layout-layout = El número o el nombre de una distribución, tal como los lista layouts, o { $next }
input-layout-example-1 = pasar a la siguiente distribución, y de la última a la primera
input-layout-example-2 = escribir con la distribución danesa

## locks
input-locks = Mostrar qué teclas de bloqueo están activadas

## sticky-keys
input-sticky-keys = Hacer que un modificador pulsado solo se mantenga para la siguiente tecla
input-sticky-keys-help = Pulsado dos veces, el modificador queda activo hasta que se vuelve a pulsar.
input-sticky-keys-state = Activarlo o desactivarlo

## slow-keys
input-slow-keys = Aceptar una tecla solo después de mantenerla pulsada un tiempo
input-slow-keys-delay = Cuánto tiempo mantener una tecla, o { $off }
input-slow-keys-example-1 = ignorar las teclas que solo se rozan
input-slow-keys-example-2 = aceptar cada tecla al instante
