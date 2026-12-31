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
       *[other] { $count } calendários chamam-se { $name }; indique um deles pelo seu id
    }
calendar-error-no-event = nenhum evento dos próximos { $days } dias se chama { $name }
calendar-error-no-call = nenhum evento dos próximos { $days } dias tem chamada
calendar-error-no-call-called = nenhum evento com chamada dos próximos { $days } dias se chama { $name }
calendar-error-not-time = { $value } não é uma hora como 2026-03-04, today ou 2026-03-04T15:30
calendar-param-calendar = O nome ou o id de um calendário
calendar-label-from = Guardado em
calendar-error-no-usual = não há calendário para algo novo; indique um
calendar-error-one-place = um calendário está num só lugar: indique uma pasta, um endereço ou uma conta
calendar-param-times = Que vezes de um evento que se repete: esta, esta e as seguintes, ou todas

## list
calendar-list = Listar os calendários
calendar-list-help = Um calendário é guardado só pelo lys-calendar, numa pasta de ficheiros .ics, num endereço na web ou no servidor de uma conta.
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

## search
calendar-search = Procurar eventos pelas suas palavras
calendar-search-help = As palavras são encontradas pelo seu início. De um evento que se repete é mostrada a próxima vez.
calendar-search-words = As palavras a procurar
calendar-search-empty = Nenhum evento tem estas palavras.

## add
calendar-add = Adicionar um calendário
calendar-add-help = Sem pasta, endereço ou conta, o calendário é guardado só neste computador.
calendar-add-example-1 = mostrar uma pasta de ficheiros .ics e escrever nela
calendar-add-example-2 = mostrar um calendário na web
calendar-add-name = Que nome dar ao calendário
calendar-add-folder = A pasta de ficheiros .ics a mostrar
calendar-add-url = O endereço na web de onde ler o calendário
calendar-add-account = A conta em que criar o calendário, pelo seu id

## remove
calendar-remove = Remover um calendário
calendar-remove-help = Um calendário guardado neste computador é eliminado com os seus eventos, e o de uma conta também no seu servidor. Uma pasta e um endereço ficam como estão.
calendar-remove-confirm = Remover o calendário { $name }?
calendar-remove-originals = Eliminar também os originais das tarefas que lhe foram atribuídas num documento ou numa conversa, que não podem ser recuperados
calendar-remove-originals-confirm = Remover o calendário { $name } e eliminar os originais, em documentos e conversas, das tarefas que lhe foram atribuídas? Esses não podem ser recuperados.
calendar-removed = Removido

## sync
calendar-sync = Sincronizar os calendários agora

## new
calendar-create = Adicionar um evento com palavras
calendar-create-help = São entendidos um dia, uma hora, um local e a repetição. Ninguém é convidado.
calendar-create-example = adicionar um almoço na sexta-feira
calendar-create-words = O quê, quando e onde
calendar-create-calendar = O calendário a que o adicionar; o habitual, se não for indicado

## edit
calendar-edit = Alterar um evento dos próximos { $days } dias
calendar-edit-help = Só muda o que for indicado. As palavras são lidas como as de um evento novo: um dia, uma hora, um local e a repetição mudam isso, e o resto é o seu novo nome. Noutro dia mantém a sua hora, e dura o mesmo que antes. De um evento que se repete muda só a próxima vez, salvo indicação em contrário.
calendar-edit-example-1 = passar um almoço e os seguintes para sexta à uma
calendar-edit-example-2 = deixar um evento sem local, noutro calendário
calendar-edit-words = O que deve mudar: um novo nome, um dia, uma hora, um local
calendar-edit-calendar = O calendário para onde o mover, com todas as suas vezes
calendar-edit-tell = A quem dizer da alteração; não a ninguém onde o servidor do calendário avisa os convidados por si próprio
calendar-error-one-time = a repetição não se altera só para uma vez: indique { $flag } later ou all

## answer
calendar-answer = Responder a um convite
calendar-answer-help = Quem organiza é avisado por correio.
calendar-answer-reply = O que responder
calendar-answer-comment = O que dizer a quem organiza

## delete
calendar-delete = Eliminar um evento dos próximos { $days } dias
calendar-delete-help = De um evento que se repete é eliminada só a próxima vez, salvo indicação em contrário.
calendar-delete-tell = A quem dizer que o evento foi cancelado; não a ninguém onde o servidor do calendário avisa os convidados por si próprio
calendar-delete-confirm = Eliminar { $name }?

## problems
calendar-label-problem = Problema
calendar-label-reason = Motivo
calendar-problems = Listar as alterações que não foram concluídas
calendar-problems-help = Um servidor pode recusar uma alteração, e uma mensagem aos convidados pode falhar. São listados eventos e tarefas.
calendar-problems-empty = Todas as alterações foram concluídas.
calendar-problem-refused = O servidor não aceitou esta alteração.
calendar-problem-unsent = Não foi possível enviar a mensagem sobre isto.
calendar-problem-copied = Isto foi alterado em dois sítios, e ambos são mantidos.
calendar-problem-revived = Isto foi eliminado noutro sítio depois de ser alterado aqui, e está de volta.
calendar-problem-restored = Isto foi alterado noutro sítio depois de ser eliminado aqui, e está de volta.

## settle
calendar-settle = Resolver uma alteração que não foi concluída
calendar-settle-help = O evento ou a tarefa fica como no servidor quando a alteração é descartada, e uma mensagem não é enviada.
calendar-settle-problem = O nome do evento ou da tarefa, ou o id do problema
calendar-settle-how = O que fazer: enviar de novo ou descartar
calendar-error-no-problem = nenhuma alteração de { $name } espera ser resolvida
calendar-error-several-problems =
    { $count ->
       *[other] { $count } alterações de { $name } não foram concluídas; indique uma pelo id
    }
calendar-error-no-retry = não há nada para enviar de novo de { $name }; descarte-o
