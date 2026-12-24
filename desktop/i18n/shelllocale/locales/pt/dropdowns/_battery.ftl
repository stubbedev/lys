dropdown-battery-title = Bateria

dropdown-battery-on-battery = Na bateria
dropdown-battery-charging = A carregar
dropdown-battery-plugged-in = Ligado à corrente
dropdown-battery-not-charging = Ligado à corrente, sem carregar
dropdown-battery-critical = Crítica

dropdown-battery-duration-hm = { $hours } h { $minutes } min
dropdown-battery-duration-m = { $minutes } min
dropdown-battery-time-remaining = { $duration } restantes
dropdown-battery-time-until-full = { $duration } até estar cheia

dropdown-battery-draw = Consumo
dropdown-battery-input = Entrada
dropdown-battery-input-watts = { $watts } de entrada
dropdown-battery-capacity = Capacidade
dropdown-battery-charged = Carregada
dropdown-battery-health = Saúde

dropdown-battery-charge-limit = Limite de carga
dropdown-battery-limit-to = Limitar a { $threshold }%
dropdown-battery-charge-limit-not-supported = O limite de carga não é suportado neste dispositivo
dropdown-battery-health-cycles = Estado, { $cycles ->
    [one] { $cycles } ciclo
   *[other] { $cycles } ciclos
}
dropdown-battery-hold = Mantida a { $limit }% para proteger a bateria
dropdown-battery-hold-until = Mantida a { $limit }% para proteger a bateria; cheia às { $time }
dropdown-battery-hold-off = A carregar até 100%: sem limite de carga
dropdown-battery-full-requested = A carregar até 100% até desligar o carregador
dropdown-battery-full-unplug = A carregar até 100% para quando costuma desligar, cheia às { $time }
dropdown-battery-full-event = A carregar até 100% para o seu evento às { $time }
dropdown-battery-charge-full = Carregar totalmente agora
dropdown-battery-charge-full-failed = Não foi possível começar a carregar totalmente

dropdown-battery-power-profile = Perfil de energia
dropdown-battery-profile-saver = Poupança
dropdown-battery-profile-balanced = Equilibrado
dropdown-battery-profile-performance = Desempenho
dropdown-battery-power-profile-not-available = O serviço de perfis de energia tem de estar ativo

dropdown-battery-no-battery-title = Nenhuma bateria detetada
dropdown-battery-no-battery-description = A funcionar com alimentação CA

dropdown-battery-devices = Dispositivos

dropdown-battery-energy = Utilizam muita energia
dropdown-battery-energy-none = Nenhuma aplicação utiliza muita energia
dropdown-battery-energy-measuring = A medir…
dropdown-battery-energy-cpu = { $percent }% de um CPU
dropdown-battery-energy-watts = { $watts }, { $percent }% de um CPU
dropdown-battery-energy-show = Mostrar
dropdown-battery-energy-quit = Sair
dropdown-battery-energy-quit-failed = Não foi possível fechar { $app }
dropdown-battery-energy-show-failed = Não foi possível mostrar { $app }
dropdown-battery-paused = Em pausa com bateria
dropdown-battery-paused-now = Em pausa até ligar à corrente
dropdown-battery-paused-failed = Não foi possível pôr em pausa
dropdown-battery-paused-resume-failed = Não foi possível retomar

battery-alert-low = Bateria fraca
battery-alert-critical = Bateria criticamente fraca
battery-alert-remaining = { $percent }% restantes
battery-alert-charged = Bateria carregada
battery-alert-charged-body = Carregada a { $percent }%, pode desligar o carregador
battery-alert-device-low = Bateria fraca: { $device }
battery-alert-device-critical = Bateria criticamente fraca: { $device }
battery-offer-low-power = Ativar o modo de poupança de energia?
battery-offer-low-power-body = { $percent }% restantes. O modo de poupança de energia reduz a taxa de atualização, escurece ligeiramente o ecrã e consulta com menos frequência até ligar o carregador.
battery-offer-low-power-action = Ativar
battery-sleep-drained = A última suspensão gastou mais bateria do que devia
battery-sleep-drained-body = Consumiu { $watts } W durante { $hours } h de suspensão, apenas { $percent }% no estado de suspensão mais profundo.
battery-sleep-blocked = Impedida de dormir profundamente por { $sources }
battery-sleep-blocked-more = Impedida de dormir profundamente por { $sources } e { $count ->
    [one] mais um
   *[other] mais { $count }
}; lysctl power sleeps lista todos
battery-sleep-hibernated = Depois ficou { $hours } h em hibernação.
battery-sleep-never-deep-body = Consumiu { $watts } W durante { $hours } h de suspensão sem nunca entrar no estado de suspensão mais profundo.
battery-sleep-no-idle-body = Consumiu { $watts } W durante { $hours } h de suspensão e não podia ir mais fundo: os CPU não têm um estado de inatividade abaixo de hlt, por isso o processador só atinge um estado profundo quando arranca com um controlador de inatividade.
battery-sleep-woken = Acordada por { $sources }
battery-sleep-woken-unaccounted = Acordou sem qualquer fonte contabilizada que o explique
battery-paused = Em pausa com bateria
battery-paused-body = Em pausa até ligar à corrente: { $units }
battery-paused-resume = Retomar nesta sessão
battery-paused-keep = Manter em execução com bateria

battery-device-generic = Dispositivo
battery-device-mouse = Rato
battery-device-touchpad = Painel tátil
battery-device-keyboard = Teclado
battery-device-controller = Comando
battery-device-pen = Caneta
