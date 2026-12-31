### lysctl agent

agent-service = os agentes de programação
agent-summary = As sessões dos agentes de programação e os seus modelos
agent-param-session = O identificador de uma sessão, ou o seu início
agent-unknown = desconhecido
agent-label-session = Sessão
agent-label-title = Título
agent-label-project = Projeto
agent-label-model = Modelo
agent-label-changed = Alterada
agent-label-cost = Custo
agent-label-window = Contexto
agent-label-output = Resposta mais longa
agent-label-reads = Um milhão lidos
agent-label-writes = Um milhão escritos
agent-by-user = Você
agent-by-agent = Agente
agent-by-session = Outra sessão
agent-empty = Não há sessões.
agent-models-empty = Não há modelos. Adicione um fornecedor nas Definições.
agent-error-limit = não pode haver menos do que nenhuma
agent-error-none-deleted = nenhuma sessão eliminada tem o identificador { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } sessões eliminadas têm um identificador que começa por { $name }
    }

## run
agent-run = Perguntar a um agente e mostrar o que responde
agent-run-help = Trabalha no projeto de uma pasta, numa sessão nova se nenhuma for indicada. Uma chamada que precisa de aprovação é recusada numa sessão nova, pois não há ninguém para responder. O que as ferramentas fazem é dito na saída de erros. Ctrl+C para-o.
agent-run-prompt = O que perguntar
agent-run-input = O que o acompanha, como um diff
agent-run-project = A pasta onde trabalhar, a atual se omitida
agent-run-session = O identificador da sessão a continuar, ou o seu início
agent-run-model = O modelo a perguntar, como fornecedor/modelo
agent-run-small-model = O modelo que escreve títulos e resumos, como fornecedor/modelo
agent-run-effort = Quanto o modelo pensa
agent-run-quiet = Mostrar só a última resposta
agent-run-approve-all = Permitir cada chamada de ferramenta sem perguntar, digam o que disserem as definições; o que as suas regras recusam continua recusado
agent-run-example-1 = Perguntar pelo projeto nesta pasta
agent-run-example-2 = Pedir uma mensagem sobre o que git diff mostra, recebido por um pipe
agent-run-waits = espera uma aprovação: { $action }
agent-error-model = { $value } não é um modelo: escreva-o como fornecedor/modelo
agent-error-no-prompt = não há nenhum pedido
agent-error-session-project = uma sessão já tem um projeto, por isso não se pode indicar outro

## list
agent-list = Listar as sessões, a última alterada primeiro
agent-list-project = A pasta do único projeto a listar
agent-list-limit = Quantas listar no máximo

## show
agent-show = Mostrar o que foi dito numa sessão

## rename
agent-rename = Dar outro título a uma sessão
agent-rename-title = O título que terá

## stop
agent-stop = Parar o que uma sessão está a fazer
agent-stop-help = Os pedidos que nela esperam são descartados.

## delete
agent-delete = Eliminar uma sessão
agent-delete-help = lysctl agent restore recupera-a durante 30 dias.

## restore
agent-restore = Recuperar uma sessão eliminada

## models
agent-models = Listar os modelos que uma sessão pode usar
agent-models-help = O custo de um modelo é por um milhão de tokens, em dólares americanos.

## watch
agent-watch = Mostrar as sessões, agora e quando mudam
