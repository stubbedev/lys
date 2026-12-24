### lysctl vpn

vpn-summary = As VPN guardadas, e a sua ativação e desativação
vpn-service = o serviço de VPN
vpn-param-vpn = O nome ou o UUID de uma VPN, tal como list os mostra
vpn-label-vpn = VPN
vpn-error-no-vpn = nenhuma VPN se chama { $name }
vpn-error-several-vpns =
    { $count ->
       *[other] { $count } VPN chamam-se { $name }; indique uma delas pelo seu UUID
    }

## status
vpn-status = Mostrar se há uma VPN ativa, e qual

## list
vpn-list = Listar as VPN guardadas e marcar as ativas
vpn-list-empty = Nenhuma VPN está guardada.

## show
vpn-show = Mostrar uma VPN guardada

## connect
vpn-connect = Ativar uma VPN guardada
vpn-connect-help = O ambiente de trabalho pede uma palavra-passe que não esteja guardada. Espera-se por um início de sessão no navegador.

## disconnect
vpn-disconnect = Desativar uma VPN, que continua guardada

## complete-sign-in
vpn-complete-sign-in = Passar a resposta do navegador ao início de sessão de VPN que a espera
vpn-complete-sign-in-help = O ambiente de trabalho executa isto quando um navegador é enviado para um endereço globalprotectcallback: no fim de um início de sessão.
vpn-complete-sign-in-uri = O endereço para onde o navegador foi enviado

## watch
vpn-watch = Mostrar o estado agora e sempre que mudar
