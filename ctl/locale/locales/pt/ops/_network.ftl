### lysctl network

network-summary = Como o computador está ligado, e as ligações guardadas
network-param-connection = O nome ou o UUID de uma ligação, tal como list os mostra
network-after-sign-in = depois de iniciar sessão
network-label-internet = Internet
network-label-over = Através de
network-label-wired = Cabo
network-label-wifi = Wi-Fi
network-label-gateway = Gateway
network-label-dns = DNS
network-error-no-connection = nenhuma ligação se chama { $name }
network-error-several-connections =
    { $count ->
       *[other] { $count } ligações chamam-se { $name }; indique uma delas pelo seu UUID
    }
network-error-no-radio = este computador não tem nenhum rádio para desligar

## status
network-status = Mostrar a que o computador está ligado

## airplane
network-airplane = Mostrar se o modo de avião está ativo, ou ativá-lo ou desativá-lo
network-airplane-help = O modo de avião desliga todos os rádios, entre eles o Wi-Fi e o Bluetooth. Sem STATE é mostrado.
network-airplane-state = Ativá-lo ou desativá-lo, ou alternar entre os dois

## list
network-list = Listar as ligações guardadas e marcar as ativas
network-list-empty = Nenhuma ligação está guardada.

## show
network-show = Mostrar uma ligação guardada

## connect
network-connect = Ativar uma ligação guardada
network-connect-help = O ambiente de trabalho pede uma palavra-passe que não esteja guardada. A uma nova rede Wi-Fi liga-se com wifi connect.

## disconnect
network-disconnect = Desativar uma ligação, que continua guardada

## autoconnect
network-autoconnect = Mostrar ou definir se uma ligação se ativa sozinha
network-autoconnect-help = Sem STATE é mostrado.
network-autoconnect-state = Deixá-la ativar-se sozinha ou não, ou alternar entre os dois

## proxy
network-proxy = Mostrar ou definir como uma ligação encontra o seu proxy
network-proxy-help = PROXY é { $none }, { $auto }, que pergunta à rede, ou o endereço de um ficheiro PAC. Sem ele é mostrado o proxy. Uma alteração aplica-se da próxima vez que a ligação for ativada.
network-proxy-proxy = O que usar a partir de agora
network-proxy-none = Ligar diretamente
network-proxy-auto = Perguntar à rede

## forget
network-forget = Eliminar uma ligação guardada e a sua palavra-passe
network-forget-confirm = Esquecer a ligação { $name } e a sua palavra-passe?
network-forgot = { $name } esquecida

## watch
network-watch = Mostrar o estado agora e sempre que mudar
