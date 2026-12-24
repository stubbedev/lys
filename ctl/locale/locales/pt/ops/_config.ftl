### lysctl config

config-summary = As definições do ambiente de trabalho
config-service = a configuração
config-param-path = A definição ou a secção
config-label-setting = Definição
config-label-value = Valor
config-label-set-by = Definido por
config-label-section = Secção
config-label-what-it-is = O que é
config-not-overridden = não substituída
config-dropped = descartada
config-every-override = Todas as substituições
config-error-no-section = nenhuma secção se chama { $name }
config-error-not-set = { $path } não está definida
config-error-no-default = { $path } não tem valor predefinido

## list
config-list = Listar as definições com os seus valores e a sua origem
config-list-help = Uma definição está como o ambiente de trabalho a fornece ({ $default }), definida pelo ficheiro de configuração ({ $config }) ou substituída por cima dele ({ $runtime }). As chaves de API e os valores de cabeçalho de um fornecedor de IA ficam ocultos.
config-list-under = Apenas as definições desta secção
config-list-empty = Não há definições desse tipo.

## get
config-get = Mostrar o valor de uma definição ou de uma secção inteira
config-get-help = O que mostra, config set volta a aceitar.
config-get-example-1 = mostrar onde está a barra
config-get-example-2 = mostrar todas as definições do relógio

## set
config-set = Substituir uma definição por cima do ficheiro de configuração
config-set-help = Uma definição de texto aceita o valor tal como está, qualquer outra lê-o como YAML. Uma shell em execução acompanha de imediato.
config-set-value = O valor, tal como get o mostra
config-set-example-1 = mover a barra
config-set-example-2 = definir a secção contida na entrada padrão

## reset
config-reset = Descartar a substituição de uma definição
config-reset-help = Volta a valer o que o ficheiro de configuração diz ou, caso contrário, o valor predefinido.
config-reset-path = A definição

## reset-all
config-reset-all = Descartar todas as substituições
config-reset-all-help = O ficheiro de configuração fica como está.
config-reset-all-confirm = Descartar todas as definições alteradas fora do ficheiro de configuração?

## sections
config-sections = Listar as secções em que estão as definições
config-sections-empty = Não há secções.

## default
config-default = Mostrar o valor de uma definição enquanto não estiver definida
config-default-help = Sem PATH são todas as definições, como um ficheiro de configuração que não altera nada.
config-default-example-1 = mostrar onde está a barra enquanto não for movida
config-default-example-2 = guardar todas as definições com o valor predefinido num ficheiro

## schema
config-schema = Mostrar o esquema JSON do ficheiro de configuração
config-schema-help = Um editor verifica e completa o ficheiro com ele. A shell guarda uma cópia junto ao ficheiro, como schema.json.
