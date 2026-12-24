### lysctl notification

notification-summary = As notificações e o modo Não incomodar
notification-service = o serviço de notificações
notification-param-id = O ID de uma notificação, tal como list o mostra
notification-param-summary = O seu título, numa linha
notification-param-body = O que diz abaixo do título
notification-param-app = O nome da aplicação de onde vem, em vez do programa que a envia
notification-param-icon = O nome de um ícone ou o caminho de uma imagem
notification-param-urgency = Quanto importa
notification-label-arrived = Chegou
notification-label-summary = Título
notification-label-body = Texto
notification-label-actions = Ações
notification-label-notifications = Notificações
notification-label-on-screen = No ecrã
notification-label-dnd = Não incomodar
notification-label-because = Motivo
notification-label-until = Até
notification-until = até
notification-error-no-notification = não há nenhuma notificação { $id }
notification-error-until-state = uma hora de fim ativa o Não incomodar, que não admite outro estado além de { $on }
notification-error-action = espera-se KEY=LABEL ou uma etiqueta
notification-error-timeout = o tempo { $timeout } não é maior do que zero
notification-error-no-action = é necessária uma ação, ou seja, um botão para premir
notification-error-unanswered = ninguém premiu um botão da notificação

## list
notification-list = Listar as notificações recebidas, as mais recentes primeiro
notification-list-help = Uma que uma aplicação envia como transitória aparece uma vez e não é guardada.
notification-list-limit = Quantas notificações listar
notification-list-match = Listar apenas as que têm este texto na aplicação, no título ou no texto, sem distinguir maiúsculas
notification-list-empty = Não há notificações.
notification-list-example-1 = listar as últimas cinco que mencionam uma fatura

## show
notification-show = Mostrar uma notificação completa, com as suas ações

## status
notification-status = Mostrar quantas notificações há e o modo Não incomodar

## create
notification-create = Enviar uma notificação e mostrar o seu ID
notification-create-help = Uma crítica fica até ser fechada e passa o Não incomodar, a menos que as definições a retenham.
notification-create-timeout = Quanto tempo fica, em vez do que as definições indicam
notification-create-example-1 = avisar que uma cópia de segurança terminou
notification-create-example-2 = alertar para um disco cheio

## ask
notification-ask = Enviar uma notificação com botões e mostrar a chave do que for premido
notification-ask-help = Uma notificação que é fechada em vez disso, ou não respondida a tempo, termina o comando com o estado { $status }. { $default } é a chave de um clique na própria notificação.
notification-ask-timeout = Quanto tempo esperar por uma resposta, em vez de esperar até haver uma
notification-ask-action = Um botão, como KEY=LABEL ou apenas uma etiqueta
notification-ask-example-1 = mostrar yes ou no
notification-ask-example-2 = esperar um minuto por um toque

## invoke
notification-invoke = Escolher uma ação de uma notificação, como ao premir o seu botão
notification-invoke-help = A aplicação que a enviou tem de continuar em execução. { $default } é um clique na própria notificação.
notification-invoke-action = A chave da ação, tal como show a mostra
notification-invoke-example-1 = abrir aquilo de que trata a notificação 12

## dismiss
notification-dismiss = Fechar notificações e esquecê-las

## clear
notification-clear = Fechar todas as notificações e esquecê-las
notification-clear-confirm = Esquecer de vez todas as notificações?

## dnd
notification-dnd = Mostrar, definir ou alternar o Não incomodar
notification-dnd-help = Enquanto está ativo, as notificações são guardadas sem serem mostradas.
notification-dnd-state = Se quer ficar sossegado, em vez de o mostrar
notification-dnd-until = Ativá-lo até uma hora como 17:30, ou durante algum tempo como 1h
notification-dnd-example-1 = ativá-lo, ou desativá-lo se estiver ativo
notification-dnd-example-2 = ativá-lo até às cinco e meia
notification-dnd-example-3 = ativá-lo durante 45 minutos

## watch
notification-watch = Mostrar o que status mostra agora e sempre que isso mudar

## incoming
notification-incoming = Mostrar cada notificação que chega
notification-incoming-help = Uma que substitui outra também é mostrada, com o mesmo ID, mas nenhuma que uma aplicação envie como transitória.
