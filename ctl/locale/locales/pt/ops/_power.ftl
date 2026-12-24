### lysctl power

power-summary = O perfil de energia, a bateria, o consumo, a suspensão e a energia dos dispositivos
power-service = o serviço de energia
power-off = desativado
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, cheia às { $time }
power-health-capacity = { $percent }, { $full } de { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } ciclo
   *[other] { $count } ciclos
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Carga
power-label-next-unplug = Próximo desligar
power-label-health = Saúde da bateria
power-label-energy = Energia
power-label-paused = Em pausa
power-label-last-sleep = Última suspensão
power-label-limit = Limite
power-label-resumes-under = Retoma abaixo de
power-label-full-by = Cheia às
power-label-dock = Base
power-label-power = Potência
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Despertares/s
power-label-impact = Impacto
power-label-unit = Unidade
power-label-scope = Âmbito
power-label-error = Erro
power-label-slept = Suspenso
power-label-for = Duração
power-label-depth = Profundidade
power-label-deepest = Estado mais profundo
power-label-drain = Consumo
power-label-woken-by = Acordado por
power-label-kept-shallow-by = Mantido leve por
power-label-hibernated = Hibernado
power-label-policy = Política
power-label-left-to = Deixado a
power-label-setting = Definição
power-label-value = Valor
power-label-why = Motivo
power-label-usb-policy = Política USB
power-label-product = Produto
power-label-wakes-from = Acorda de
power-label-stands-for = Representa
power-error-without = funciona sem { $part } neste computador
power-error-measure = medir durante { $time }

## status
power-status = Mostrar o perfil, a bateria, a potência consumida, o que está em pausa e a última suspensão
power-status-help = Uma parte sem a qual o lys-power funciona, como num computador sem esse hardware, aparece desativada. O próximo desligar é o que os desligares registados a esta hora da semana preveem para hoje.

## profile
power-profile = Mostrar ou mudar o perfil de energia
power-profile-help = Sem PROFILE, é mostrado o ativo.
power-profile-profile = O perfil para o qual mudar
power-profile-example-1 = passar ao seguinte, do mais poupado ao mais rápido

## limit
power-limit = Mostrar ou definir a carga em que a bateria para
power-limit-help = Sem PERCENT, é mostrado o limite, com o motivo pelo qual a bateria se retém ou carrega por completo. Um limite de 100 não retém nada.
power-limit-percent = A carga em que parar, em percentagem

## full
power-full = Carregar a 100% até ao próximo desligar

## energy
power-energy = Mostrar a energia que cada aplicação usa, a mais gulosa primeiro
power-energy-help = Com bateria, o lys-power mede o tempo todo e responde de imediato. Caso contrário, começa a medir, e a resposta espera até ter coberto o tempo pedido.
power-energy-for = O tempo mínimo de medição, até { $longest }
power-energy-empty = Nenhuma aplicação esteve ocupada.
power-error-measure-time = { $time } não é um tempo de medição válido, que é no máximo { $longest }

## paused
power-paused = Listar as unidades em segundo plano escolhidas para pausar com bateria, e quais estão em pausa
power-paused-empty = Não há unidades escolhidas para pausar.

## resume
power-resume = Retomar as unidades em pausa até ao próximo desligar

## sleeps
power-sleeps = Mostrar como correram as últimas suspensões, a mais recente primeiro
power-sleeps-help = Cada uma com a sua profundidade, o que tirou da bateria, o que a manteve leve e o que a acordou.
power-sleeps-empty = Ainda não foi medida nenhuma suspensão.

## devices
power-devices = Mostrar a definição que desliga cada dispositivo inativo, e porque é gerida ou deixada como está
power-devices-help = Um valor que o lys-power ainda tem de definir é mostrado com aquele para o qual está a passar. Enquanto outro gestor de energia estiver a correr, todas as definições ficam a cargo dele.
power-devices-empty = Nenhum dispositivo tem uma definição de energia.

## wakers
power-wakers = Listar os dispositivos que podem acordar o computador
power-wakers-help = Com a política USB battery, os dispositivos USB amovíveis perdem essa capacidade com bateria; com keep, todos os dispositivos a mantêm.
power-wakers-empty = Nenhum dispositivo pode acordar o computador.
