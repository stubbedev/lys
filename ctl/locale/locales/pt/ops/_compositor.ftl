### lysctl compositor

compositor-summary = O compositor lys-wm: a sua configuração, os seus atalhos e as suas ações
compositor-none = nenhum
compositor-label-binary = Executável
compositor-label-protocol = Protocolo
compositor-label-config-problems = Problemas de configuração
compositor-label-submap = Submapa
compositor-label-overview = Vista geral
compositor-label-reduced-motion = Movimento reduzido
compositor-label-cast = Transmissão de ecrã dinâmica
compositor-label-problem = Problema
compositor-label-chord = Combinação
compositor-label-action = Ação
compositor-label-flags = Opções
compositor-label-surface = Superfície
compositor-label-layer = Camada
compositor-label-keyboard = Teclado
compositor-label-upgraded = Atualizado
compositor-label-process = Processo
compositor-label-clients = Clientes
compositor-label-windows = Janelas
compositor-error-events-limited = os eventos falam de todas as janelas, e algumas não devem ser alcançadas

## status
compositor-status = Mostrar o estado do compositor

## binary
compositor-binary = Mostrar o caminho do lys-wm que a sessão executa

## reload
compositor-reload = Voltar a ler a configuração e listar o que dela não foi aplicado
compositor-reload-help = Uma configuração que não pode ser lida é recusada, e a atual mantém-se.

## problems
compositor-problems = Listar o que o último carregamento da configuração não aplicou
compositor-problems-empty = A configuração está aplicada por completo.
compositor-problems-refused = A configuração foi recusada, e a anterior mantém-se.

## dismiss-notice
compositor-dismiss-notice = Ocultar o aviso no ecrã sobre a configuração ou uma atualização falhada

## dispatch
compositor-dispatch = Executar ações pelo nome, como faz um atalho de teclado
compositor-dispatch-help = Cada ACTION é uma ação com os seus argumentos, entre aspas. São executadas por ordem e de uma só vez, e param na primeira que falhar. https://stubbedev.github.io/lys/wm/actions enumera-as; a maioria tem um comando próprio em window, workspace, output e input.
compositor-dispatch-action = O nome de uma ação, seguido dos seus argumentos
compositor-dispatch-example-1 = abrir um terminal a partir do compositor
compositor-dispatch-example-2 = abrir um na área de trabalho 3
compositor-dispatch-example-3 = mostrar o que cada fotograma volta a desenhar

## watch
compositor-watch = Mostrar o que acontece até o lys-wm terminar
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc descreve os eventos.
compositor-watch-event = Os eventos a mostrar; se omitidos, todos
compositor-watch-snapshot = Mostrar primeiro os eventos que constroem o estado atual
compositor-watch-example-1 = mostrar cada evento, um objeto JSON por linha
compositor-watch-example-2 = mostrar o submapa agora e sempre que mudar

## binds
compositor-binds = Listar os atalhos de teclado
compositor-binds-empty = A configuração não atribui nenhuma tecla.

## submap
compositor-submap = Mostrar ou escolher o submapa cujos atalhos estão em vigor
compositor-submap-default = Os atalhos predefinidos estão em vigor.
compositor-submap-submap = O nome do submapa, ou { $reset } para os atalhos predefinidos
compositor-submap-example-1 = mudar para os atalhos do submapa resize
compositor-submap-example-2 = voltar aos atalhos predefinidos

## layers
compositor-layers = Listar as barras, os painéis e os fundos
compositor-layers-empty = Não há superfícies de camada.

## overview
compositor-overview = Mostrar se a vista geral está aberta, ou abri-la e fechá-la
compositor-overview-state = Abri-la, fechá-la ou alternar entre as duas
compositor-overview-of = As janelas a mostrar: as da área de trabalho, da saída ou da aplicação em foco
compositor-overview-example-1 = abrir a vista geral, ou fechá-la
compositor-overview-example-2 = mostrar todas as janelas da aplicação em foco

## show-desktop
compositor-show-desktop = Afastar as janelas para chegar ao ambiente de trabalho, ou trazê-las de volta
compositor-show-desktop-state = Afastá-las, trazê-las de volta ou alternar entre as duas
compositor-show-desktop-all = Em todas as saídas em vez de só na que está sob o ponteiro

## cast
compositor-cast = Mostrar o que as transmissões de ecrã dinâmicas mostram
compositor-cast-help = Os comandos cast de window e output apontam-nas para um.
compositor-cast-window = janela { $window }
compositor-cast-output = saída { $output }
compositor-cast-nothing = nada

## stop-cast
compositor-stop-cast = Não mostrar nada nas transmissões de ecrã dinâmicas

## upgrade
compositor-upgrade = Passar a sessão para outro lys-wm, mantendo as suas janelas
compositor-upgrade-help = É recusado, e a sessão fica como estava, quando um cliente não pode ser mantido.
compositor-upgrade-binary = O caminho do novo lys-wm
compositor-upgrade-notice = Mostrar uma recusa ou uma falha em todas as saídas até ser dispensada
compositor-upgrade-example-1 = passar para o lys-wm instalado
compositor-upgrade-unchanged = não, já executa esse ficheiro

## exit
compositor-exit = Terminar a sessão
compositor-exit-confirm = Terminar a sessão e fechar todas as janelas?
