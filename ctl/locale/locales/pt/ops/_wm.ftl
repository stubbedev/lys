### lysctl wm

wm-summary = O compositor lys-wm: a sua configuração, os seus atalhos e as suas ações
wm-none = nenhum
wm-label-binary = Executável
wm-label-protocol = Protocolo
wm-label-config-problems = Problemas de configuração
wm-label-submap = Submapa
wm-label-overview = Vista geral
wm-label-reduced-motion = Movimento reduzido
wm-label-cast = Transmissão de ecrã dinâmica
wm-label-problem = Problema
wm-label-chord = Combinação
wm-label-action = Ação
wm-label-flags = Opções
wm-label-surface = Superfície
wm-label-layer = Camada
wm-label-keyboard = Teclado
wm-label-upgraded = Atualizado
wm-label-process = Processo
wm-label-clients = Clientes
wm-label-windows = Janelas
wm-error-events-limited = os eventos falam de todas as janelas, e algumas não devem ser alcançadas

## status
wm-status = Mostrar o estado do compositor

## binary
wm-binary = Mostrar o caminho do lys-wm que a sessão executa

## reload
wm-reload = Voltar a ler a configuração e listar o que dela não foi aplicado
wm-reload-help = Uma configuração que não pode ser lida é recusada, e a atual mantém-se.

## problems
wm-problems = Listar o que o último carregamento da configuração não aplicou
wm-problems-empty = A configuração está aplicada por completo.
wm-problems-refused = A configuração foi recusada, e a anterior mantém-se.

## dismiss-notice
wm-dismiss-notice = Ocultar o aviso no ecrã sobre a configuração ou uma atualização falhada

## dispatch
wm-dispatch = Executar ações pelo nome, como faz um atalho de teclado
wm-dispatch-help = Cada ACTION é uma ação com os seus argumentos, entre aspas. São executadas por ordem e de uma só vez, e param na primeira que falhar. https://stubbedev.github.io/lys/wm/actions enumera-as; a maioria tem um comando próprio em window, workspace, output e input.
wm-dispatch-action = O nome de uma ação, seguido dos seus argumentos
wm-dispatch-example-1 = abrir um terminal a partir do compositor
wm-dispatch-example-2 = abrir um na área de trabalho 3
wm-dispatch-example-3 = mostrar o que cada fotograma volta a desenhar

## watch
wm-watch = Mostrar o que acontece até o lys-wm terminar
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc descreve os eventos.
wm-watch-event = Os eventos a mostrar; se omitidos, todos
wm-watch-snapshot = Mostrar primeiro os eventos que constroem o estado atual
wm-watch-example-1 = mostrar cada evento, um objeto JSON por linha
wm-watch-example-2 = mostrar o submapa agora e sempre que mudar

## binds
wm-binds = Listar os atalhos de teclado
wm-binds-empty = A configuração não atribui nenhuma tecla.

## submap
wm-submap = Mostrar ou escolher o submapa cujos atalhos estão em vigor
wm-submap-default = Os atalhos predefinidos estão em vigor.
wm-submap-submap = O nome do submapa, ou { $reset } para os atalhos predefinidos
wm-submap-example-1 = mudar para os atalhos do submapa resize
wm-submap-example-2 = voltar aos atalhos predefinidos

## layers
wm-layers = Listar as barras, os painéis e os fundos
wm-layers-empty = Não há superfícies de camada.

## overview
wm-overview = Mostrar se a vista geral está aberta, ou abri-la e fechá-la
wm-overview-state = Abri-la, fechá-la ou alternar entre as duas
wm-overview-of = As janelas a mostrar: as da área de trabalho, da saída ou da aplicação em foco
wm-overview-example-1 = abrir a vista geral, ou fechá-la
wm-overview-example-2 = mostrar todas as janelas da aplicação em foco

## show-desktop
wm-show-desktop = Afastar as janelas para chegar ao ambiente de trabalho, ou trazê-las de volta
wm-show-desktop-state = Afastá-las, trazê-las de volta ou alternar entre as duas
wm-show-desktop-all = Em todas as saídas em vez de só na que está sob o ponteiro

## cast
wm-cast = Mostrar o que as transmissões de ecrã dinâmicas mostram
wm-cast-help = Os comandos cast de window e output apontam-nas para um.
wm-cast-window = janela { $window }
wm-cast-output = saída { $output }
wm-cast-nothing = nada

## stop-cast
wm-stop-cast = Não mostrar nada nas transmissões de ecrã dinâmicas

## upgrade
wm-upgrade = Passar a sessão para outro lys-wm, mantendo as suas janelas
wm-upgrade-help = É recusado, e a sessão fica como estava, quando um cliente não pode ser mantido.
wm-upgrade-binary = O caminho do novo lys-wm
wm-upgrade-notice = Mostrar uma recusa ou uma falha em todas as saídas até ser dispensada
wm-upgrade-example-1 = passar para o lys-wm instalado
wm-upgrade-unchanged = não, já executa esse ficheiro

## exit
wm-exit = Terminar a sessão
wm-exit-confirm = Terminar a sessão e fechar todas as janelas?
