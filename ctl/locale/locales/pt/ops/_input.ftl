### lysctl input

input-summary = Os dispositivos de entrada, o esquema do teclado e as teclas de bloqueio
input-label-number = Número
input-label-caps-lock = Caps Lock
input-label-num-lock = Num Lock
input-label-scroll-lock = Scroll Lock
input-error-no-active-layout = o teclado não tem nenhum esquema ativo
input-error-no-layout = nenhum esquema se chama { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } esquemas chamam-se { $name }; indique um pelo seu número
    }
input-error-delay = { $value } não é { $off } nem um tempo de 0ms a { $longest }ms

## list
input-list = Listar os dispositivos de entrada
input-list-empty = Não há dispositivos de entrada.

## layouts
input-layouts = Listar os esquemas do teclado e marcar o ativo
input-layouts-empty = O teclado não tem nenhum esquema.

## layout
input-layout = Mostrar ou escolher o esquema do teclado
input-layout-layout = O número ou o nome de um esquema, tal como layouts os lista, ou { $next }
input-layout-example-1 = passar ao esquema seguinte, e do último ao primeiro
input-layout-example-2 = escrever com o esquema dinamarquês

## locks
input-locks = Mostrar que teclas de bloqueio estão ativas

## sticky-keys
input-sticky-keys = Manter para a tecla seguinte um modificador premido sozinho
input-sticky-keys-help = Premido duas vezes, o modificador fica ativo até voltar a ser premido.
input-sticky-keys-state = Ativá-lo ou desativá-lo

## slow-keys
input-slow-keys = Aceitar uma tecla só depois de ser mantida premida algum tempo
input-slow-keys-delay = Quanto tempo manter uma tecla premida, ou { $off }
input-slow-keys-example-1 = ignorar as teclas apenas roçadas
input-slow-keys-example-2 = aceitar cada tecla de imediato
