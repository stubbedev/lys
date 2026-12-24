### lysctl app

app-summary = As aplicações instaladas, e qual abre o quê
app-param-app = O id ou o nome de uma aplicação, tal como list os mostra
app-param-type = Um tipo como image/png, uma extensão de ficheiro como .png, ou o início de uma ligação como https:
app-label-comment = Comentário
app-label-command = Comando
app-label-opens = Abre
app-label-action = Ação
app-no-opener = nenhuma aplicação abre { $type }
app-error-action-and-target = uma ação não abre ficheiros: indique um destino ou uma ação, não ambos
app-error-reach-portal = contactar o portal, que guarda as suas próprias aplicações predefinidas
app-error-unknown-ending = não se conhece nenhum tipo de ficheiro que termine em { $ending }
app-error-not-type = { $value } não é um tipo como image/png, .png ou https:

## list
app-list = Listar as aplicações
app-list-all = Listar também as aplicações que os menus omitem
app-list-empty = Não há aplicações.

## show
app-show = Mostrar uma aplicação, o seu comando e as suas ações

## start
app-start = Iniciar uma aplicação, com ficheiros ou ligações se forem indicados
app-start-help = A aplicação sobrevive ao terminal a partir do qual é iniciada.
app-start-example-1 = abrir uma ligação no Firefox
app-start-example-2 = iniciá-la com uma das ações que show lista
app-start-target = Um ficheiro ou uma ligação a abrir
app-start-action = Uma das ações da aplicação

## run
app-run = Executar um comando que sobrevive ao terminal
app-run-help = O comando é executado sem shell e sem entrada nem saída, na pasta atual. Coloque -- antes de um comando com opções próprias.
app-run-example-1 = reproduzir um ficheiro até o mpv ser fechado
app-run-example-2 = executar uma linha de shell
app-run-command = O programa, depois os seus argumentos

## openers
app-openers = Listar as aplicações que abrem um tipo e marcar a predefinida
app-openers-example-1 = listar o que abre um documento PDF
app-openers-empty = Nenhuma aplicação abre este tipo.

## default
app-default = Mostrar ou definir a aplicação que abre um tipo
app-default-help = Sem APP é mostrada a predefinida.
app-default-example-1 = mostrar o que abre um documento PDF
app-default-example-2 = abrir ligações no Firefox
app-default-app = O id ou o nome da aplicação a usar a partir de agora

## reset-default
app-reset-default = Deixar o sistema voltar a escolher a aplicação que abre um tipo
