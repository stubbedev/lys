### lysctl window

window-summary = As janelas: o foco, o lugar e a forma como cada uma é mostrada
window-param-window = O ID da janela; se omitido, a que tem o foco
window-param-id = O ID da janela
window-param-scratchpad = O nome do scratchpad
window-param-workspace = A área de trabalho
window-state-unresponsive = não responde
window-state-urgent = urgente
window-state-floating = flutuante
window-state-fullscreen = ecrã inteiro
window-state-maximized = maximizada
window-state-pinned = fixada
window-state-minimized = minimizada
window-state-swallowed = absorvida
window-label-position = Posição
window-label-process = Processo
window-subject = janela { $window } de { $app }, { $title }
window-error-no-window = nenhuma janela { $window }
window-error-not-target = { $value } não é o ID de uma janela nem um destino
window-state-help = Sem STATE, o estado é mostrado.
window-state-state = Ativar, desativar ou alternar entre os dois
window-on-scrolling = Destina-se a uma área de trabalho com deslocamento.

## list
window-list = Listar as janelas, as mais antigas primeiro, e marcar a que tem o foco
window-list-empty = Não há janelas.

## show
window-show = Mostrar uma janela

## pick
window-pick = Aguardar um clique numa janela e mostrar o seu ID
window-pick-help = Escape cancela.

## icon
window-icon = Mostrar o ícone que uma janela deu a si própria, em PNG
window-icon-example-1 = guardar o ícone da janela 7
window-icon-size = O lado pretendido em píxeis: é mostrada a imagem mais próxima

## focus
window-focus = Dar o foco a uma janela
window-focus-help = Uma janela noutra área de trabalho é mostrada lá, e uma minimizada regressa. Além de um ID, WINDOW pode ser left, right, up ou down, last para a janela que teve o foco antes, urgent para uma que pede atenção, floating ou tiled para as janelas desse tipo na área de trabalho, ou parent e child para o grupo em redor da janela com o foco e de volta.
window-focus-example-1 = dar o foco à janela 7
window-focus-example-2 = dar o foco à janela da esquerda
window-focus-example-3 = voltar à janela que teve o foco antes
window-focus-window = O ID da janela, ou onde está
window-focus-left = a janela da esquerda
window-focus-right = a janela da direita
window-focus-up = a janela acima
window-focus-down = a janela abaixo
window-focus-last = a janela que teve o foco antes
window-focus-urgent = a janela que pede atenção
window-focus-floating = as janelas flutuantes
window-focus-tiled = as janelas em mosaico
window-focus-parent = o grupo em redor da janela com o foco
window-focus-child = descer de novo a partir de um grupo

## close
window-close = Pedir a uma janela que feche

## minimize
window-minimize = Ocultar uma janela com as suas caixas de diálogo

## restore
window-restore = Recuperar uma janela minimizada e dar-lhe o foco
window-restore-window = O ID da janela; se omitido, a última minimizada

## summon
window-summon = Trazer para aqui a janela de uma aplicação e dar-lhe o foco, ou iniciar a aplicação
window-summon-example-1 = trazer um terminal para esta área de trabalho, ou abrir um
window-summon-app = Uma expressão regular sem espaços a que o ID da aplicação corresponde
window-summon-command = O comando de shell a executar quando não existe tal janela

## float
window-float = Mostrar ou definir se uma janela flutua

## fullscreen
window-fullscreen = Mostrar ou definir se uma janela cobre a sua saída
window-fullscreen-example-1 = pôr a janela em ecrã inteiro, ou sair dele
window-fullscreen-example-2 = deixar um leitor de vídeo preencher o seu mosaico
window-fullscreen-fake = Deixar a janela onde está e apenas dizer-lhe que está em ecrã inteiro

## maximize
window-maximize = Mostrar ou definir se uma janela preenche a área utilizável
window-maximize-help = { window-state-help } Uma janela maximizada deixa as barras à vista.

## pin
window-pin = Mostrar ou definir se uma janela fica em todas as áreas de trabalho
window-pin-help = { window-state-help } Uma janela em mosaico passa primeiro a flutuar.

## swallow
window-swallow = Mostrar ou definir se uma janela oculta o seu terminal
window-swallow-help = { window-state-help } Está ativado para uma janela mostrada no lugar do terminal a partir do qual foi iniciada.

## move
window-move = Mover uma janela
window-move-help = Na margem da sua área de trabalho, a janela passa para a saída vizinha. Out retira-a do seu grupo.
window-move-way = Em que direção, ou para fora do seu grupo

## swap
window-swap = Trocar uma janela com a vizinha
window-swap-help = Cada lugar mantém o seu tamanho.
window-swap-direction = Em que direção

## resize
window-resize = Aumentar ou diminuir uma janela
window-resize-example-1 = torná-la 40 píxeis mais larga e 20 mais baixa
window-resize-width = Os píxeis a somar à largura
window-resize-height = Os píxeis a somar à altura

## place
window-place = Pôr uma janela a flutuar sobre uma parte do ecrã
window-place-help = Restore devolve a janela ao sítio onde estava, flutuante ou em mosaico.
window-place-position = A parte da área utilizável

## move-to-workspace
window-move-to-workspace = Mover uma janela para uma área de trabalho
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = enviar a janela para a área de trabalho 3
window-move-to-workspace-example-2 = levá-la para uma área de trabalho nova
window-move-to-workspace-follow = Mostrar essa área de trabalho, com o foco na janela

## move-to-output
window-move-to-output = Mover uma janela para uma saída e dar-lhe lá o foco
window-move-to-output-output = A saída: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Mover uma janela para um scratchpad

## group
window-group = Envolver uma janela num grupo novo
window-group-layout = Como o grupo dispõe as suas janelas
window-group-ephemeral = Desfazer o grupo quando restar uma só janela

## regroup
window-regroup = Alterar a disposição do grupo de uma janela
window-regroup-help = Toggle-tabs alterna entre separadores e a divisão anterior, opposite entre as duas divisões.
window-regroup-layout = A nova disposição

## tab
window-tab = Mostrar um separador do grupo de separadores mais próximo em redor da janela com o foco
window-tab-tab = O número do separador a partir de 1, next ou prev
window-tab-wrap = Continuar na outra ponta depois do último separador

## lock-tabs
window-lock-tabs = Manter as janelas novas fora do grupo de separadores mais próximo em redor de uma janela
window-lock-tabs-state = Bloquear o grupo, desbloqueá-lo ou alternar entre os dois

## equalize
window-equalize = Dar partes iguais às janelas do grupo de uma janela
window-equalize-all = Fazê-lo para cada grupo da área de trabalho

## consume
window-consume = Mover uma janela para a coluna ao lado
window-consume-help = { window-on-scrolling }
window-consume-side = O lado em que está a coluna

## expel
window-expel = Tirar uma janela para uma coluna só sua
window-expel-help = { window-on-scrolling }

## center
window-center = Deslocar a coluna de uma janela para o meio da saída
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Definir a largura da coluna de uma janela
window-column-width-help = WIDTH é uma parte da saída como 50%, píxeis como 800px, qualquer um com + ou - para a alterar nessa medida, ou next e prev para as predefinições da configuração. { window-on-scrolling }
window-column-width-example-1 = ocupar metade da saída
window-column-width-example-2 = ocupar mais um décimo
window-column-width-example-3 = passar à predefinição seguinte
window-column-width-width = A largura, ou a alteração

## column-layout
window-column-layout = Mostrar as janelas da coluna de uma janela empilhadas ou em separadores
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = Como mostrá-las

## set
window-set = Dar a uma janela uma regra própria até que feche
window-set-help = KEY e VALUE são os de uma regra de janela na configuração do lys-wm, e prevalecem sobre todas as regras de lá.
window-set-example-1 = tornar a janela 7 translúcida
window-set-example-2 = dar-lhe uma margem vermelha
window-set-key = A chave da regra
window-set-value = O seu valor, como no ficheiro de configuração

## cast
window-cast = Mostrar uma janela nas transmissões de ecrã dinâmicas
window-cast-help = Uma transmissão de ecrã dinâmica continua sem interrupção quando é apontada para outra coisa.
