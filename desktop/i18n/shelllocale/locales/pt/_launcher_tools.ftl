launcher-encoding-encoded = { $encoding } codificado
launcher-encoding-decoded = { $encoding } descodificado
launcher-jwt-header = Cabeçalho JWT, assinatura não verificada
launcher-jwt-claims = Claims JWT, assinatura não verificada
launcher-jwt-unverified = A assinatura não está verificada: qualquer pessoa pode escrever estas claims.
launcher-hash-of-text = { $hash } do texto
launcher-action-copy-hash = Copiar { $hash }
launcher-generated-uuid = UUID aleatório
launcher-generated-password = Palavra-passe aleatória, { $length ->
    [one] { $length } carácter
   *[other] { $length } caracteres
}
launcher-timestamp-unix = Hora Unix
launcher-timestamp-local = Hora local, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gama
launcher-color-clipped = Fora de sRGB, mostrada cortada
launcher-color-contrast = Contraste com o fundo
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA só para texto grande
launcher-color-contrast-fails = { $ratio }:1, demasiado baixo para texto
launcher-transform-upper = Maiúsculas
launcher-transform-lower = Minúsculas
launcher-transform-title = Iniciais Maiúsculas
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, formatado
launcher-transform-minify = JSON, minimizado
launcher-transform-trim = Linhas aparadas
launcher-transform-sort = Linhas ordenadas
launcher-transform-of-clipboard = { $transform }, da área de transferência
launcher-section-timers = Temporizadores
launcher-timer-start-timer = Iniciar um temporizador de { $span }
launcher-timer-start-stopwatch = Iniciar um cronómetro
launcher-timer-remind-in = Lembrar-me daqui a { $span }
launcher-timer-remind-at = Lembrar-me às { $time }
launcher-timer-remind-on = Lembrar-me { $time }
launcher-timer-kind-timer = Temporizador
launcher-timer-kind-reminder = Lembrete
launcher-timer-kind-stopwatch = Cronómetro
launcher-timer-left = Faltam { $time }
launcher-timer-running-for = A decorrer há { $time }
launcher-timer-reminds-at = Às { $time }
launcher-reminder-not-added = O lembrete não foi adicionado
launcher-timer-gone = O temporizador já não está a decorrer
launcher-action-stop-stopwatch = Parar
launcher-action-cancel-timer = Cancelar
launcher-action-copy-without-unit = Copiar sem unidade
launcher-action-copy-without-separators = Copiar sem separadores
launcher-action-copy-precision = Copiar com precisão…
launcher-answer-decimals = { $places ->
    [0] Sem casas decimais
    [one] { $places } casa decimal
   *[other] { $places } casas decimais
}
launcher-picker-calculator-history = Histórico da calculadora
launcher-action-use-in-calculation = Usar num novo cálculo
launcher-footer-large-type = Texto grande
