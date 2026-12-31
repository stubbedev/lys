### lysctl e lys-mcp: o que cada comando diz

ctl-summary = Controlar o ambiente de trabalho lys

## Help
ctl-title-usage = Utilização:
ctl-title-arguments = Argumentos
ctl-title-options = Opções
ctl-title-commands = Comandos
ctl-title-examples = Exemplos
ctl-title-more = Mais
ctl-title-exit-status = Estado de saída
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Multimédia e captura
ctl-area-system = Sistema
ctl-area-apps = Aplicações
ctl-option-json = Mostrar o resultado em JSON, e uma observação como uma linha por valor
ctl-option-help = Mostrar como usar o comando
ctl-option-version = Mostrar a versão
ctl-option-yes = Fazê-lo sem perguntar
ctl-command-help = Mostrar como usar um comando
ctl-command-completion = Mostrar as conclusões automáticas de uma shell
ctl-command-man = Mostrar a página de manual
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } se for omitido)
ctl-param-secret = { $help } ({ $stdin } pede-o, ou lê a entrada padrão)
ctl-param-stdin = { $help } ({ $stdin } lê a entrada padrão)
ctl-exit-done = concluído
ctl-exit-failed = falhou
ctl-exit-misused = a linha de comandos está errada
ctl-exit-not-running = o serviço não está em execução
ctl-exit-refused = recusado ou cancelado
ctl-exit-other-version = o serviço fala outra versão do seu protocolo
ctl-run-help = Execute «{ $command }» para saber como o usar.
ctl-version = { $program } versão { $version }
ctl-man-section = Comandos do utilizador
ctl-man-name = Nome
ctl-man-synopsis = Sinopse
ctl-effect-read = Não altera nada.
ctl-effect-write = Altera o que pode ser revertido.
ctl-effect-destructive = O que faz não pode ser anulado.
ctl-effect-undoes = O comando que mostra anula-o.
ctl-effect-undoes-sometimes = O que faz não pode ser anulado, a menos que mostre o comando que o anula.
ctl-effect-confirms = Pode perguntar primeiro; { $flag } responde que sim.
ctl-content-help = É mostrado byte a byte. Em JSON é texto, ou dados em base64 quando não é texto UTF-8.

## Questions
ctl-confirm-choices = [s/N]
ctl-confirm-yes-short = s
ctl-confirm-yes = sim
ctl-enter-secret = { $what }:
ctl-secret-value = o valor

## Results
ctl-yes = sim
ctl-no = não

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } não está em execução
ctl-error-not-running-provided = { $service } não está em execução (é fornecido por { $provider })
ctl-error-timeout = { $service } não respondeu a tempo
ctl-error-missing = falta { $name }
ctl-error-no-parameter = não existe o parâmetro { $name }
ctl-error-not-one-of = { $value } não é um de { $values }
ctl-error-not-duration = { $value } não é uma duração como 30s ou 5m
ctl-error-not-utf8 = não é texto UTF-8
ctl-error-not-boolean = { $value } não é true nem false
ctl-error-not-number = { $value } não é um número
ctl-error-not-natural = { $value } não é um número inteiro de 0 a { $largest }
ctl-error-not-integer = { $value } não é um número inteiro
ctl-error-not-array = { $name }: { $value } não é uma matriz
ctl-error-not-json-type = { $name }: { $value } não é um valor JSON do tipo { $type }
ctl-error-not-level = { $value } não é um nível de 0 a 100 nem um passo como +5 ou -10
ctl-error-empty = está vazio
ctl-error-no-path = "" não é um caminho
ctl-error-find-file = encontrar o ficheiro { $value }
ctl-error-unknown-account = conta desconhecida: { $name }
ctl-error-unknown-folder = pasta desconhecida: { $name }
ctl-error-unknown-app = aplicação desconhecida: { $name }
ctl-error-unknown-path = caminho desconhecido: { $name }
ctl-error-unknown-launcher-row = linha do lançador desconhecida: { $name }
ctl-error-write-json = escrever o resultado em JSON
ctl-error-write-result = escrever o resultado
ctl-error-nobody-to-ask = { $question } Não há ninguém a quem perguntar; { $flag } responde que sim
ctl-error-read-answer = ler a resposta
ctl-error-cancelled = cancelado
ctl-error-secret-on-command-line = { $name }: um segredo não deve ir na linha de comandos; indique { $stdin } para que seja pedido, ou para o ler da entrada padrão
ctl-error-stdin-taken = { $name }: a entrada padrão já foi lida para outro valor
ctl-error-read-stdin = { $name }: ler a entrada padrão
ctl-error-too-many = { $value } é um argumento a mais
ctl-error-no-command = não existe o comando { $command }
ctl-error-no-command-near = não existe o comando { $command }; queria dizer { $near }?
ctl-error-flag-value = argumento { $value } inválido para a opção «{ $flag }»
ctl-error-no-flag = opção desconhecida: { $flag }
ctl-error-flag-needs-value = a opção precisa de um argumento: { $flag }
ctl-error-flag-syntax = sintaxe de opção errada: { $flag }
ctl-error-shell = SHELL é uma de { $shells }
ctl-error-write-completions = escrever as conclusões automáticas de { $shell }
ctl-error-write-manual = escrever a página de manual
ctl-error-read-terminal = ler as definições do terminal
ctl-error-hide-typing = impedir o terminal de mostrar o que é escrito
ctl-error-show-typing = fazer o terminal voltar a mostrar o que é escrito
ctl-error-not-connected = este programa não está ligado ao bus
ctl-error-close-bus = fechar a ligação ao bus

## Services
ctl-service-compositor = o compositor
ctl-service-shell = a shell

## What several nouns share
ctl-on = ligado
ctl-off = desligado
ctl-workspace-help = Uma área de trabalho é o seu número, o nome que lhe dá uma regra de áreas de trabalho, e+1 ou e-1 para a seguinte ou a anterior aberta de todas as saídas, m+1 ou m-1 para a da saída ativa, vazio para o número livre mais baixo, ou previous para a que era mostrada antes.
ctl-toward-output = o seu nome, uma direção a partir da saída ativa, ou next
ctl-error-no-focused-output = nenhuma saída tem o foco
ctl-error-no-output-called = nenhuma saída se chama { $name }
ctl-error-any-window = isto pode atingir qualquer janela, e está aberta uma que não deve ser alcançada
ctl-error-no-app-called = nenhuma aplicação se chama { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } aplicações chamam-se { $name }; indique uma pelo seu id
    }
ctl-to-undo = para anular:
ctl-undo = Anular uma alteração
ctl-undo-help = Uma alteração pode ser anulada uma vez, enquanto o { $program } estiver em execução.
ctl-undo-change = O que a alteração mostrou
ctl-edit-clear = Uma parte a esvaziar; pode ser repetida
ctl-error-edit-nothing = não há nada a alterar: indique o que deve mudar ou o que esvaziar
ctl-error-edit-both = { $part } é indicado e também para esvaziar
ctl-error-edit-empty = { $part } é indicado sem nada: esvazie-o com { $flag }
ctl-param-account = O nome, o endereço ou o id de uma conta
ctl-error-no-account-called = nenhuma conta se chama { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } contas chamam-se { $name }; indique uma pelo seu id
    }
ctl-error-connection-gone = a ligação { $uuid } já não existe

## Labels that many results have
ctl-label-name = Nome
ctl-label-state = Estado
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Saída
ctl-label-app = Aplicação
ctl-label-device = Dispositivo
ctl-label-size = Tamanho
ctl-label-icon = Ícone
ctl-label-kind = Tipo
ctl-label-address = Endereço
ctl-label-workspace = Área de trabalho
ctl-label-volume = Volume
ctl-label-muted = Sem som
ctl-label-used = Usado
ctl-label-title = Título
ctl-label-profile = Perfil
ctl-label-folder = Pasta
ctl-label-file = Ficheiro
ctl-label-path = Caminho
ctl-label-description = Descrição
ctl-label-account = Conta
ctl-label-layout = Esquema
ctl-label-type = Tipo
ctl-label-status = Estado
ctl-label-total = Total
ctl-label-available = Disponível
ctl-label-modified = Modificado
ctl-label-date = Data
ctl-label-automatic = Automático
ctl-label-port = Porta
ctl-label-error = Erro
