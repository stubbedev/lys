launcher-encoding-encoded = { $encoding } codificado
launcher-encoding-decoded = { $encoding } decodificado
launcher-jwt-header = Cabecera JWT, firma sin verificar
launcher-jwt-claims = Claims JWT, firma sin verificar
launcher-jwt-unverified = La firma no está verificada: cualquiera puede escribir estos claims.
launcher-hash-of-text = { $hash } del texto
launcher-action-copy-hash = Copiar { $hash }
launcher-generated-uuid = UUID aleatorio
launcher-generated-password = Contraseña aleatoria, { $length ->
    [one] { $length } carácter
   *[other] { $length } caracteres
}
launcher-timestamp-unix = Hora Unix
launcher-timestamp-local = Hora local, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gama
launcher-color-clipped = Fuera de sRGB, mostrado recortado
launcher-color-contrast = Contraste con el fondo
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA solo para texto grande
launcher-color-contrast-fails = { $ratio }:1, demasiado bajo para texto
launcher-transform-upper = Mayúsculas
launcher-transform-lower = Minúsculas
launcher-transform-title = Tipo Título
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, con formato
launcher-transform-minify = JSON, minimizado
launcher-transform-trim = Líneas recortadas
launcher-transform-sort = Líneas ordenadas
launcher-transform-of-clipboard = { $transform }, del portapapeles
launcher-section-timers = Temporizadores
launcher-timer-start-timer = Iniciar un temporizador de { $span }
launcher-timer-start-stopwatch = Iniciar un cronómetro
launcher-timer-remind-in = Recordarme en { $span }
launcher-timer-remind-at = Recordarme a las { $time }
launcher-timer-remind-on = Recordarme { $time }
launcher-timer-kind-timer = Temporizador
launcher-timer-kind-reminder = Recordatorio
launcher-timer-kind-stopwatch = Cronómetro
launcher-timer-left = Quedan { $time }
launcher-timer-running-for = En marcha desde hace { $time }
launcher-timer-reminds-at = A las { $time }
launcher-reminder-not-added = No se añadió el recordatorio
launcher-timer-gone = El temporizador ya no está en marcha
launcher-action-stop-stopwatch = Detener
launcher-action-cancel-timer = Cancelar
launcher-action-copy-without-unit = Copiar sin unidad
launcher-action-copy-without-separators = Copiar sin separadores
launcher-action-copy-precision = Copiar con precisión…
launcher-answer-decimals = { $places ->
    [0] Sin decimales
    [one] { $places } decimal
   *[other] { $places } decimales
}
launcher-picker-calculator-history = Historial de la calculadora
launcher-action-use-in-calculation = Usar en un nuevo cálculo
launcher-footer-large-type = Texto grande
