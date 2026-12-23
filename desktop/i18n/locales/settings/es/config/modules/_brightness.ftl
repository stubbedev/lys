### lys-shell Configuration - Brightness Module

## Brightness Module Configuration

settings-modules-brightness-level-icons = Iconos de nivel
    .description = Iconos que se muestran en los distintos niveles de brillo, de tenue a máximo

settings-modules-brightness-border-show = Mostrar el borde
    .description = Muestra un borde alrededor del botón

settings-modules-brightness-border-color = Color del borde
    .description = Token de color del borde

settings-modules-brightness-icon-show = Mostrar el icono
    .description = Muestra el icono del módulo

settings-modules-brightness-tooltip = Mostrar descripción emergente
    .description = Muestra el estado del módulo en una descripción emergente al pasar el puntero

settings-modules-brightness-icon-color = Color del icono
    .description = Color de primer plano del icono

settings-modules-brightness-icon-bg-color = Fondo del icono
    .description = Color de fondo del contenedor del icono

settings-modules-brightness-label = Etiqueta
    .description = Cuándo se muestra la etiqueta junto al icono: siempre, al pasar el puntero o nunca

settings-modules-brightness-label-color = Color de la etiqueta
    .description = Color del texto de la etiqueta

settings-modules-brightness-label-max-length = Longitud máxima de la etiqueta
    .description = Caracteres que muestra la etiqueta antes de recortarse; 0 no la recorta nunca

settings-modules-brightness-min-brightness = Brillo mínimo
    .description = Mínimo (%) para la acción de ajuste y para lysctl output brightness, de modo que atenuar nunca oscurezca del todo; use el conmutador de apagado para llegar al 0%

settings-modules-brightness-enable-external = Monitores externos
    .description = Controla los monitores externos mediante DDC/CI; necesita el módulo i2c-dev y acceso a /dev/i2c-*

settings-modules-brightness-button-bg-color = Fondo del botón
    .description = Color de fondo del botón

settings-modules-brightness-format = Formato
    .description = Lo que muestra la etiqueta, compuesto por los valores del elemento y texto propio

settings-modules-brightness-left-click = Clic izquierdo
    .description = Acción al hacer clic izquierdo

settings-modules-brightness-right-click = Clic derecho
    .description = Acción al hacer clic derecho

settings-modules-brightness-middle-click = Clic central
    .description = Acción al hacer clic central

settings-modules-brightness-scroll-up = Desplazar hacia arriba
    .description = Acción al desplazar hacia arriba

settings-modules-brightness-scroll-down = Desplazar hacia abajo
    .description = Acción al desplazar hacia abajo

settings-modules-brightness-thresholds = Umbrales
    .description = Umbrales de color que cambian según el nivel de brillo

## Format placeholders

settings-modules-brightness-format-placeholder-percent = Brillo (0-100)
