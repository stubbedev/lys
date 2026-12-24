### lysctl calendar

calendar-summary = Os eventos dos calendários, e as suas chamadas
calendar-service = o serviço de calendário
calendar-param-event = O nome ou o uid de um evento
calendar-label-calendar = Calendário
calendar-label-when = Quando
calendar-label-event = Evento
calendar-label-location = Local
calendar-label-call = Chamada
calendar-label-link = Ligação
calendar-label-attendees = Participantes
calendar-nothing = nada nos próximos { $days } dias
calendar-error-no-calendar = nenhum calendário se chama { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } calendários chamam-se { $name }; indique um deles pela sua pasta
    }
calendar-error-no-event = nenhum evento dos próximos { $days } dias se chama { $name }
calendar-error-no-call = nenhum evento dos próximos { $days } dias tem chamada
calendar-error-no-call-called = nenhum evento com chamada dos próximos { $days } dias se chama { $name }
calendar-error-not-time = { $value } não é uma hora como 2026-03-04, today ou 2026-03-04T15:30

## list
calendar-list = Listar os calendários
calendar-list-help = Os calendários são pastas de ficheiros .ics, que o vdirsyncer e outros preenchem. As definições do relógio dizem quais o ambiente de trabalho mostra.
calendar-list-empty = Nenhum calendário está configurado.

## events
calendar-events = Listar os eventos da próxima semana, ou de outros dias
calendar-events-help = Uma hora é um dia como 2026-03-04, today, tomorrow ou yesterday, ou um minuto como 2026-03-04T15:30. Cada ocorrência de um evento que se repete é listada.
calendar-events-example-1 = listar os eventos de hoje
calendar-events-example-2 = listar um mês de um calendário
calendar-events-from = Quando começar; agora, se não for indicado
calendar-events-until = Quando parar, depois do dia inteiro se for um dia; uma semana após o início, se não for indicado
calendar-events-calendar = O nome do único calendário a listar
calendar-events-empty = Não há eventos.

## show
calendar-show = Mostrar por inteiro um evento dos próximos { $days } dias
calendar-show-help = De um evento que se repete mostra a primeira ocorrência que ainda não passou.

## next
calendar-next = Mostrar o evento que começa a seguir
calendar-next-help = Os eventos que duram dias inteiros são omitidos.

## join
calendar-join = Abrir a chamada do evento em curso ou do seguinte
calendar-join-help = Encontra as ligações do Google Meet, Microsoft Teams, Zoom e Jitsi Meet num evento.
calendar-join-event = O nome ou o uid de um evento com chamada

## watch
calendar-watch = Mostrar o evento que começa a seguir, agora e quando passar a ser outro
