### lysctl bluetooth

bluetooth-summary = O adaptador Bluetooth e os dispositivos à volta
bluetooth-connected = ligado
bluetooth-paired = emparelhado
bluetooth-new = novo
bluetooth-scanning = a procurar
bluetooth-label-battery = Bateria
bluetooth-label-trusted = De confiança
bluetooth-label-signal = Sinal
bluetooth-label-bluetooth = Bluetooth
bluetooth-label-connected = Ligados
bluetooth-label-discoverable = Visível
bluetooth-label-scanning = A procurar
bluetooth-param-device = O nome ou o endereço de um dispositivo, tal como list os mostra
bluetooth-identity = { $name } ({ $details })
bluetooth-identity-nameless = { $name }, que não indica o seu nome ({ $details })
bluetooth-identity-renamed = { $name }, que se chama a si próprio { $itself } ({ $details })
bluetooth-error-no-device = nenhum dispositivo se chama { $name }
bluetooth-error-several-devices =
    { $count ->
       *[other] { $count } dispositivos chamam-se { $name }; indique um deles pelo endereço
    }
bluetooth-error-no-adapter = este computador não tem adaptador Bluetooth
bluetooth-error-off = está desligado; bluetooth power liga-o
bluetooth-error-gone = o dispositivo { $address } já não está presente

## status
bluetooth-status = Mostrar o adaptador e o que está ligado

## watch
bluetooth-watch = Mostrar o estado agora e sempre que mudar

## power
bluetooth-power = Mostrar se o Bluetooth está ligado, ou ligá-lo ou desligá-lo
bluetooth-power-help = Sem STATE, o estado é mostrado.
bluetooth-power-state = Ligá-lo ou desligá-lo, ou alternar entre os dois

## discoverable
bluetooth-discoverable = Mostrar ou definir se outros dispositivos podem encontrar este computador
bluetooth-discoverable-help = Sem STATE, é mostrado. O adaptador desativa-o sozinho passado algum tempo.
bluetooth-discoverable-state = Deixar que o encontrem ou não, ou alternar entre os dois

## name
bluetooth-name = Mostrar ou definir o nome que os outros dispositivos veem
bluetooth-name-help = Sem NAME, o nome é mostrado.
bluetooth-name-name = Como chamar este computador

## list
bluetooth-list = Listar os dispositivos e assinalar os ligados
bluetooth-list-help = Os dispositivos são os emparelhados e os detetados recentemente; scan procura mais.
bluetooth-list-empty = Não há dispositivos.

## scan
bluetooth-scan = Procurar dispositivos e listá-los
bluetooth-scan-help = Um dispositivo só se anuncia enquanto está ligado e pronto a emparelhar.
bluetooth-scan-for = Durante quanto tempo procurar, no máximo { $longest }
bluetooth-scan-empty = Não foi detetado nenhum dispositivo.
bluetooth-error-scan-time = { $time } não é um tempo de procura válido, que é no máximo { $longest }

## show
bluetooth-show = Mostrar um dispositivo, a sua bateria e o seu sinal

## connect
bluetooth-connect = Ligar um dispositivo, emparelhando-o primeiro se for novo
bluetooth-connect-help = O ambiente de trabalho pede o código quando o emparelhamento precisa de um. Um dispositivo nunca emparelhado tem de estar pronto a emparelhar e ter sido detetado por scan pouco antes.
bluetooth-consent-connect = Ligar { $device }? Está emparelhado, mas não é de confiança.
bluetooth-consent-pair = Emparelhar com { $device }? A partir daí liga-se sem perguntar, e um teclado ou um rato controla este computador.

## disconnect
bluetooth-disconnect = Desligar um dispositivo, que continua emparelhado

## forget
bluetooth-forget = Remover um dispositivo e o seu emparelhamento
bluetooth-forget-help = Para voltar a usar o dispositivo, é preciso emparelhá-lo de novo.
bluetooth-forget-confirm = Esquecer { $device } e o seu emparelhamento?
bluetooth-forgot = { $device } esquecido

## trust
bluetooth-trust = Mostrar ou definir se um dispositivo se liga sem perguntar
bluetooth-trust-help = Sem STATE, é mostrado.
bluetooth-trust-state = Confiar nele ou não, ou alternar entre os dois

## rename
bluetooth-rename = Dar a um dispositivo um nome à sua escolha
bluetooth-rename-name = Como chamá-lo
