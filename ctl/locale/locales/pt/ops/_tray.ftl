### lysctl tray

tray-summary = Os itens que as aplicações põem na área de notificação, e os seus menus
tray-service = a área de notificação
tray-gone = removido
tray-label-menu = Menu
tray-label-entry = Entrada
tray-label-enabled = Disponível
tray-param-item = O ID ou o título de um item, tal como list os mostra
tray-error-no-item = nenhum item da área de notificação se chama { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } itens da área de notificação chamam-se { $name }; indique um pelo seu ID
    }
tray-error-no-choice = nenhuma opção se chama { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } opções chamam-se { $name }; indique uma pelo seu ID
    }

## list
tray-list = Listar os itens da área de notificação
tray-list-help = Um item está { $active }, { $passive } quando a sua aplicação não tem nada a comunicar, ou { $attention } quando pede atenção.
tray-list-empty = A área de notificação está vazia.

## activate
tray-activate = Fazer o que faz um clique num item
tray-activate-help = O que isso é, decide-o a sua aplicação. Um item que só tem um menu não pode ser ativado.

## menu
tray-menu = Listar o que se pode escolher no menu de um item
tray-menu-help = Uma entrada de um submenu aparece depois dos nomes dos submenus em que está. Uma aplicação pode voltar a numerar as suas entradas sempre que o menu abre.
tray-menu-empty = O menu está vazio.

## choose
tray-choose = Escolher uma entrada no menu de um item
tray-choose-entry = O ID ou a etiqueta de uma entrada, tal como menu os mostra
tray-choose-example-1 = escolher uma entrada pela sua etiqueta

## watch
tray-watch = Mostrar cada item agora e sempre que aparece, muda ou desaparece
