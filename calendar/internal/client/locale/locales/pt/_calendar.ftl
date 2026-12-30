calendar-date = { $day } de { $month } de { $year }
calendar-long-date = { $weekday }, { $day } de { $month } de { $year }
calendar-month = { $month } de { $year }
calendar-months = { $from } – { $to } de { $year }
calendar-months-years = { $from } de { $from-year } – { $to } de { $year }
calendar-week-number = Semana { $number }

calendar-view-choose = Vista
calendar-view-day = Dia
calendar-view-work-week = Semana de trabalho
calendar-view-week = Semana
calendar-view-month = Mês
calendar-view-year = Ano
calendar-view-agenda = Agenda
calendar-view-todos = Tarefas

calendar-view-show-all = Mostrar todos os eventos de dia inteiro
calendar-view-show-fewer = Mostrar menos eventos de dia inteiro
calendar-all-day = Dia inteiro
calendar-today = Hoje
calendar-tomorrow = Amanhã
calendar-yesterday = Ontem
calendar-busy = Ocupado
calendar-untitled = Sem título
calendar-view-tentative = provisório
calendar-view-declined = recusado
calendar-view-busy = ocupado
calendar-view-no-events = Sem eventos
calendar-view-more = Mais { $shown }
calendar-view-events =
    { $count ->
        [one] { $shown } evento
       *[other] { $shown } eventos
    }
calendar-new-event = Novo evento
calendar-previous-month = Mês anterior
calendar-next-month = Mês seguinte

calendar-previous = Recuar
calendar-previous-days = 3 dias anteriores
calendar-next = Avançar
calendar-next-days = 3 dias seguintes
calendar-go-to-date = Ir para a data
calendar-next-pane = Painel seguinte
calendar-sidebar-toggle = Mostrar ou ocultar a barra lateral
calendar-sidebar-show = Mostrar barra lateral
calendar-sidebar-hide = Ocultar barra lateral
calendar-sidebar-close = Fechar a barra lateral
calendar-sync = Sincronizar agora
calendar-undo = Anular
calendar-redo = Refazer
calendar-declined-toggle = Mostrar ou ocultar os eventos recusados
calendar-accounts = Contas…
calendar-settings = Definições…
calendar-settings-failed = Não foi possível abrir as Definições
calendar-shortcuts = Atalhos de teclado
calendar-keys-views = Vistas
calendar-keys-days = Dias
calendar-keys-changes = Alterações
calendar-keys-window = Janela

calendar-calendars = Calendários
calendar-kind-local = Neste computador
calendar-kind-folder = Pastas
calendar-kind-subscription = Subscrições
calendar-kind-online = Online
calendar-kind-contacts = Contactos
calendar-state-offline = Sem ligação
calendar-state-syncing = A sincronizar
calendar-state-sign-in = É preciso iniciar sessão

calendar-unavailable = Não há calendários para mostrar
calendar-unavailable-why = O serviço de calendário não respondeu.
calendar-try-again = Tentar novamente
calendar-cancel = Cancelar
calendar-close = Fechar
calendar-read-failed = Não foi possível ler alguns dias.
calendar-offline = Sem ligação. As alterações são enviadas quando houver ligação.
calendar-offline-waiting =
    { $count ->
        [one] Sem ligação. { $count } alteração é enviada quando houver ligação.
       *[other] Sem ligação. { $count } alterações são enviadas quando houver ligação.
    }
calendar-problems =
    { $count ->
        [one] 1 alteração precisa da sua atenção
       *[other] { $count } alterações precisam da sua atenção
    }
calendar-problems-show = Mostrar
calendar-problem-refused = O servidor não aceitou esta alteração.
calendar-problem-not-deleted = O servidor não eliminou isto.
calendar-problem-unsent = Não foi possível enviar a mensagem sobre isto.
calendar-problem-copied = Isto foi alterado em dois sítios. Agora tem os dois.
calendar-problem-revived = Isto foi eliminado noutro sítio depois de o alterar. Está de volta.
calendar-problem-restored = Isto foi alterado noutro sítio depois de o eliminar. Está de volta.
calendar-problem-drop = Anular a minha alteração
calendar-problem-do-not-send = Não enviar
calendar-problem-seen = OK
calendar-problem-dropped = A sua alteração foi anulada
calendar-sync-failed = Não foi possível sincronizar os calendários
calendar-change-failed = Não foi possível guardar a alteração
calendar-undo-changed = Foi alterado entretanto e não pode ser anulado
calendar-undo-failed = Não foi possível anular a alteração
calendar-todo-done = Tarefa concluída
calendar-todo-reopened = Tarefa reaberta

calendar-short-date = { $weekday }, { $day } de { $month }
calendar-short-date-year = { $weekday }, { $day } de { $month } de { $year }

calendar-event = Evento
calendar-event-title = Título
calendar-event-when = Quando
calendar-event-where = Onde
calendar-event-calendar = Calendário
calendar-event-people = Pessoas
calendar-event-call = Chamada
calendar-event-note = Nota
calendar-event-reminder = Lembrete
calendar-event-repeat = Repetição
calendar-event-link = Ligação
calendar-event-busy = Mostrar como ocupado
calendar-event-private = Privado
calendar-event-more = Mais…
calendar-starts-on = Começa a
calendar-starts-at = Começa às
calendar-ends-on = Termina a
calendar-ends-at = Termina às
calendar-join = Entrar
calendar-add = Adicionar
calendar-save = Guardar
calendar-delete = Eliminar
calendar-organizer = Organiza
calendar-answer-accepted = Vai
calendar-answer-declined = Não vai
calendar-answer-tentative = Talvez
calendar-answer-none = Ainda sem resposta

calendar-repeat-none = Não se repete
calendar-repeat-workdays = Todos os dias úteis
calendar-repeat-custom = Repetição própria
calendar-repeat-days =
    { $count ->
        [one] Todos os dias
       *[other] A cada { $count } dias
    }
calendar-repeat-weeks =
    { $count ->
        [one] Todas as semanas
       *[other] A cada { $count } semanas
    }
calendar-repeat-months =
    { $count ->
        [one] Todos os meses
       *[other] A cada { $count } meses
    }
calendar-repeat-years =
    { $count ->
        [one] Todos os anos
       *[other] A cada { $count } anos
    }
calendar-repeat-on = { $every }: { $days }
calendar-repeat-until = { $every } até { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } vez
       *[other] { $every }, { $count } vezes
    }

calendar-remind-none = Sem lembrete
calendar-remind-start = Ao começar
calendar-remind-custom = A uma hora própria
calendar-remind-minutes =
    { $count ->
        [one] { $count } minuto antes
       *[other] { $count } minutos antes
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } hora antes
       *[other] { $count } horas antes
    }
calendar-remind-days =
    { $count ->
        [one] { $count } dia antes
       *[other] { $count } dias antes
    }
calendar-remind-day =
    { $count ->
        [0] No próprio dia às { $time }
        [one] Na véspera às { $time }
       *[other] { $count } dias antes às { $time }
    }

calendar-ask-save = Guardar as alterações?
calendar-ask-change = Quais alterar?
calendar-ask-remove = Eliminar o evento?
calendar-ask-delete = Quais eliminar?
calendar-ask-delete-originals = Eliminar também o original?
calendar-delete-originals-note = { $count ->
    [one] Esta tarefa foi-lhe atribuída num documento ou numa conversa. Eliminá-la elimina lá o original, que não pode ser recuperado.
   *[other] { $count } destas tarefas foram-lhe atribuídas num documento ou numa conversa. Eliminá-las elimina lá os originais, que não podem ser recuperados.
}
calendar-delete-originals = Eliminar também lá
calendar-ask-move-originals = Mover e eliminar o original?
calendar-move-originals-note = { $count ->
    [one] Esta tarefa foi-lhe atribuída num documento ou numa conversa. Movê-la para outra lista elimina lá o original, que não pode ser recuperado.
   *[other] { $count } destas tarefas foram-lhe atribuídas num documento ou numa conversa. Movê-las para outra lista elimina lá os originais, que não podem ser recuperados.
}
calendar-move-originals = Mover e eliminar lá
calendar-scope-this = Só este
calendar-scope-later = Este e os seguintes
calendar-scope-all = Todos
calendar-tell-guests = Avisar os convidados
calendar-server-tells-guests = O servidor do calendário avisa os convidados por si próprio.
calendar-server-tells-organizer = O servidor do calendário avisa o organizador de que não vai comparecer.

calendar-no-calendar = Não há calendário a que adicionar
calendar-read-only = Este calendário não pode ser alterado
calendar-read-event-failed = Não foi possível ler o evento
calendar-read-todo-failed = Não foi possível ler a tarefa
calendar-event-gone = O evento já não existe
calendar-todo-gone = A tarefa já não existe
calendar-event-added = Evento adicionado
calendar-event-changed = Evento alterado
calendar-event-moved = Evento movido
calendar-event-deleted = Evento eliminado
calendar-event-kept = Evento não alterado
calendar-event-edit = Editar

calendar-todo = Tarefa
calendar-open-message = Abrir a mensagem
calendar-open-note = Abrir a nota
calendar-open-contact = Abrir o contacto
calendar-open-event = Abrir o evento
calendar-open-todo = Abrir a tarefa
calendar-open-day = Abrir o dia
calendar-open-link = Abrir
calendar-todo-new = Nova tarefa
calendar-todo-add = Adicionar uma tarefa
calendar-todo-day = Dia
calendar-todo-no-day = Sem dia
calendar-todo-time = Hora
calendar-todo-priority = Prioridade
calendar-todo-list = Lista
calendar-todo-added = Tarefa adicionada
calendar-todo-changed = Tarefa alterada
calendar-todo-kept = Tarefa não alterada
calendar-todo-moved = Tarefa movida
calendar-todo-deleted = Tarefa eliminada
calendar-todos-upcoming = Próximas
calendar-todos-all = Todas
calendar-todos-late = Em atraso
calendar-todos-done = Feitas
calendar-todos-none = Nada para fazer
calendar-todos-none-why = Escreva acima o que há, com um dia se o tiver.
calendar-todos-none-today = Tudo feito por hoje
calendar-todos-none-today-why = Não resta nada. Aproveite o resto do dia.
calendar-todos-none-sifted = Nada corresponde
calendar-todos-none-sifted-why = Retire um filtro acima para ver mais.
calendar-todos-all-title = Todas as tarefas
calendar-todos-show = Mostrar no calendário
calendar-no-list = Não há lista a que adicionar
calendar-priority-none = Sem prioridade
calendar-priority-high = Prioridade alta
calendar-priority-medium = Prioridade média
calendar-priority-low = Prioridade baixa
calendar-keys-chosen = Evento ou tarefa escolhidos
calendar-open = Abrir
calendar-todo-check = Marcar como feita
calendar-todo-up = Mover a tarefa para cima
calendar-todo-down = Mover a tarefa para baixo
calendar-todo-nest = Tornar parte da tarefa acima
calendar-todo-unnest = Retirar da sua tarefa
calendar-arrange = Agrupar, ordenar e filtrar
calendar-group = Agrupar
calendar-sort = Ordenar
calendar-sort-placed = Como na lista
calendar-sort-day = Por dia
calendar-sort-priority = Por prioridade
calendar-sort-name = Por nome
calendar-todo-tag = Etiqueta
calendar-sift-none = Mostrar tudo
calendar-sift-drop = Deixar de filtrar por { $filter }
calendar-group-nothing = Sem grupos
calendar-group-list = Por lista
calendar-group-day = Por dia
calendar-group-priority = Por prioridade
calendar-group-add = Adicionar uma tarefa a { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } tarefa
   *[other] { $count } tarefas
}
calendar-todos-week = Esta semana
calendar-todos-later = Mais tarde
calendar-todo-parts = { $done } de { $all } partes feitas
calendar-todo-set-day = Definir dia
calendar-todo-set-priority = Definir prioridade
calendar-todo-set-list = Mover para uma lista
calendar-todo-choose-day = Escolher um dia…
calendar-next-week = Próxima semana
calendar-todo-reopen = Reabrir
calendar-todo-fold = Recolher ou expandir
calendar-todo-layout = Alternar entre lista e quadro
calendar-todos-as-list = Lista
calendar-todos-as-board = Quadro
calendar-todo-carry = Mover a tarefa para a coluna seguinte
calendar-todo-literal = Manter como texto
calendar-todo-parts-title = Partes
calendar-todo-part-add = Adicionar uma parte

calendar-answer-accept = Aceitar
calendar-answer-decline = Recusar
calendar-answered-accepted = Convite aceito
calendar-answered-tentative = Respondeu talvez
calendar-answered-declined = Convite recusado
calendar-invited-by = { $who } convida você
calendar-people-suggestions = Pessoas encontradas
calendar-people-remove = Remover { $who }
calendar-people-free = Todos estão livres nesse horário
calendar-people-unknown = Não se sabe quando { $who } pode vir.
calendar-people-unread = “{ $text }” não é um endereço e não foi convidado
calendar-find-time = Encontrar um horário
calendar-find-time-none = Nenhum horário das próximas duas semanas serve para todos
calendar-find-time-failed = Não foi possível encontrar um horário
calendar-repeat-choose = Personalizada…
calendar-repeat-every = A cada
calendar-repeat-unit = Unidade
calendar-repeat-weekdays = Dias da semana
calendar-repeat-month-day = Dia do mês
calendar-repeat-ends = Termina
calendar-repeat-never = Não termina
calendar-repeat-end-on = Até
calendar-repeat-end-after = Número de vezes
calendar-repeat-count = Número de vezes
calendar-repeat-last-day = Último dia
calendar-repeat-day-number = no dia { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } está ocupado nesse horário.
       *[other] { $who } estão ocupados nesse horário.
    }
calendar-unit-days =
    { $count ->
        [one] dia
       *[other] dias
    }
calendar-unit-weeks =
    { $count ->
        [one] semana
       *[other] semanas
    }
calendar-unit-months =
    { $count ->
        [one] mês
       *[other] meses
    }
calendar-unit-years =
    { $count ->
        [one] ano
       *[other] anos
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] na primeira { $weekday }
        [second] na segunda { $weekday }
        [third] na terceira { $weekday }
        [fourth] na quarta { $weekday }
        [fifth] na quinta { $weekday }
       *[last] na última { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] no primeiro { $weekday }
        [second] no segundo { $weekday }
        [third] no terceiro { $weekday }
        [fourth] no quarto { $weekday }
        [fifth] no quinto { $weekday }
       *[last] no último { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] no primeiro { $weekday }
        [second] no segundo { $weekday }
        [third] no terceiro { $weekday }
        [fourth] no quarto { $weekday }
        [fifth] no quinto { $weekday }
       *[last] no último { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Mais
calendar-keys-files = Arquivos e impressão
calendar-print = Imprimir…
calendar-print-failed = Não foi possível imprimir
calendar-import = Importar…
calendar-import-to = Adicionar “{ $name }” a qual calendário?
calendar-file-failed = Não foi possível abrir “{ $name }”
calendar-file-unknown = “{ $name }” não é um calendário, uma pessoa nem um e-mail
calendar-dropped = O que você soltou
calendar-received = O evento está atualizado conforme a mensagem
calendar-received-unknown = É sobre um evento que não está nos seus calendários
calendar-export = Exportar…
calendar-export-which = Qual calendário exportar?
calendar-export-failed = Não foi possível salvar “{ $name }”
calendar-exported = “{ $name }” salvo
calendar-subscribe-to = Assinar { $address }?
calendar-subscribe = Assinar
calendar-subscribed = Assinatura adicionada
calendar-find = Buscar
calendar-find-what = Eventos e tarefas
calendar-find-found = Encontrados
calendar-find-none = Nada encontrado
calendar-find-failed = Não foi possível buscar
calendar-imported =
    { $count ->
        [one] { $count } evento adicionado
       *[other] { $count } eventos adicionados
    }
calendar-sidebar-width = Largura da barra lateral
calendar-pick-day = Dia
calendar-mail-failed = O Correio não responde
