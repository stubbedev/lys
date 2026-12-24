### lysctl output

output-summary = As saídas: o seu foco, a sua alimentação, a sua luz e o que mostram
output-service-brightness = o serviço de brilho
output-service-auto-brightness = o brilho automático
output-service-night-light = a luz noturna
output-empty = Não há saídas.
output-until-reload = Isto dura até o lys-wm voltar a ler a sua configuração.
output-when-enabled = Uma saída desativada aplica-o assim que for ativada.
output-param-name = O nome da saída
output-param-or-focused = O nome da saída; se omitido, a que tem o foco
output-param-or-all = O nome da saída; se omitido, todas
output-param-toward = A saída: { ctl-toward-output }
output-label-mode = Modo
output-label-scale = Escala
output-label-position = Posição
output-label-rotation = Rotação
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Erro do shader
output-label-frames = Fotogramas
output-is-primary = principal
output-mirrors = espelha { $output }
output-disabled = desativada
output-preferred = preferido
output-not-supported = não suportado
output-error-scale = { $value } não é uma escala acima de 0
output-error-zoom = { $value } não é in, out, reset nem um fator
output-error-not-dimmable = nenhuma saída com brilho regulável se chama { $name }
output-error-focus-unknown = não se sabe que saída tem o foco; indique uma

## list
output-list = Listar as saídas e marcar a que tem o foco

## show
output-show = Mostrar uma saída

## focus
output-focus = Dar o foco a uma saída e à janela com foco nela

## power
output-power = Ligar ou desligar as saídas
output-power-help = Uma saída desligada mantém as suas janelas, e só este comando a volta a ligar.
output-power-state = Ligá-las, desligá-las ou mudar para o outro estado
output-power-example-1 = desligar todas as saídas
output-power-example-2 = desligar uma, ou voltar a ligá-la

## modes
output-modes = Listar os modos que as saídas podem mostrar e marcar os atuais
output-modes-help = Também lista as saídas desativadas.

## mode
output-mode = Definir o tamanho e a taxa de atualização de uma saída
output-mode-help = modes lista o que uma saída pode mostrar. { output-when-enabled } { output-until-reload }
output-mode-mode = O seu tamanho em píxeis e, após um @, a taxa de atualização em hertz; se omitida, a mais rápida
output-mode-example-1 = mostrar esse tamanho a 144 hertz
output-mode-example-2 = mostrar esse tamanho tão depressa quanto a saída consiga

## scale
output-scale = Definir o tamanho a que uma saída desenha
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Quantas vezes o tamanho dos seus píxeis, de 0.25 a 10
output-scale-example-1 = desenhar uma vez e meia maior

## rotate
output-rotate = Rodar ou inverter o que uma saída mostra
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = Quanto está rodada no sentido anti-horário, em graus; uma invertida, depois de espelhada da esquerda para a direita
output-rotate-example-1 = mostrá-lo num monitor colocado na vertical

## enable
output-enable = Trazer de volta à disposição uma saída desativada

## disable
output-disable = Retirar uma saída da disposição
output-disable-help = As suas áreas de trabalho passam para outra saída, o que power off não faz. A última saída que mostra o ambiente de trabalho mantém-se. { output-until-reload }

## primary
output-primary = Tornar uma saída a principal

## clear-primary
output-clear-primary = Não deixar nenhuma saída como principal

## mirror
output-mirror = Fazer uma saída mostrar o que outra mostra
output-mirror-shown = O nome da saída que mostra
output-mirror-example-1 = mostrar o ecrã do portátil no projetor

## unmirror
output-unmirror = Devolver as suas próprias áreas de trabalho a uma saída que espelha outra

## create
output-create = Adicionar uma saída virtual e mostrar o seu nome
output-create-mode = O seu tamanho em píxeis e, após um @, a taxa de atualização em hertz quando não for 60
output-create-name = O seu nome; se omitido, o lys-wm escolhe um
output-create-scale = A sua escala; se omitida, a da configuração
output-create-example-1 = adicionar uma saída para partilhar ou transmitir
output-create-example-2 = adicionar uma para um tablet

## remove
output-remove = Remover uma saída virtual
output-remove-help = As suas áreas de trabalho passam para outra saída, como quando se desliga um cabo.

## zoom
output-zoom = Ampliar a saída sob o ponteiro
output-zoom-to = in, out, reset ou um fator de 1 a 16
output-zoom-example-1 = ampliar mais metade, em torno do ponteiro
output-zoom-example-2 = ampliar três vezes
output-zoom-example-3 = voltar a mostrar tudo

## cast
output-cast = Mostrar uma saída nas transmissões de ecrã dinâmicas
output-cast-help = Uma transmissão de ecrã dinâmica continua sem parar quando é apontada para outra coisa.

## frames
output-frames = Contar os fotogramas que cada saída mostrou

## brightness
output-brightness = Mostrar ou definir o brilho de uma saída
output-brightness-help = Sem LEVEL, o brilho é mostrado. Uma alteração para no nível mais baixo que a configuração do lys-shell permite, e é mostrado o nível alcançado.
output-brightness-level = O nível de 0 a 100, ou um passo como +5 ou -10
output-brightness-example-1 = pôr a saída com foco a 50%
output-brightness-example-2 = aumentá-lo 10 pontos
output-brightness-example-3 = baixar outra 10 pontos

## resume-auto-brightness
output-resume-auto-brightness = Deixar a luz da divisão voltar a definir o brilho
output-resume-auto-brightness-help = O brilho automático faz uma pausa quando o brilho é alterado à mão.

## night-light
output-night-light = Mostrar ou definir se as saídas mostram cores mais quentes à noite
output-night-light-help = Sem STATE, é mostrado, com a temperatura de cor enquanto estiver ligada. Um horário volta a ligá-la ou desligá-la na sua próxima mudança.
output-night-light-state = Ligá-la, desligá-la ou alternar entre as duas
output-night-light-example-1 = ligá-la, ou desligá-la se estiver ligada

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Mostrar uma temperatura de cor durante { $seconds } segundo
   *[other] Mostrar uma temperatura de cor durante { $seconds } segundos
}
output-preview-night-light-help = Depois, as saídas mostram o que mostravam antes, a luz noturna se estiver ligada.
output-preview-night-light-kelvin = A temperatura de cor, de { $warmest }, a mais quente, a { $coolest }
output-preview-night-light-example-1 = ver quão quentes são 3000 kelvin
