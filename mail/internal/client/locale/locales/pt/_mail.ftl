### lys-mail-client

mail-title = Correio
mail-folders = Pastas
mail-messages = Mensagens
mail-unified-inbox = Todas as caixas de entrada
mail-folder-inbox = Caixa de entrada
mail-folder-drafts = Rascunhos
mail-folder-sent = Enviadas
mail-folder-archive = Arquivo
mail-folder-junk = Lixo eletrónico
mail-folder-trash = Reciclagem
mail-account-offline = Sem ligação
mail-account-syncing = A sincronizar
mail-account-failed = Falhou
mail-account-sign-in = É preciso iniciar sessão
mail-unread-count = { $count ->
    [one] Uma por ler
   *[other] { $count } por ler
}
mail-thread-count = { $count ->
    [one] Uma mensagem
   *[other] { $count } mensagens
}
mail-unread = Por ler
mail-has-attachments = Com anexos
mail-flagged = Sinalizada
mail-unknown-sender = Remetente desconhecido
mail-no-subject = (sem assunto)
mail-view-threaded = Agrupar as mensagens por conversa
mail-sync = Procurar correio novo
mail-sync-failed = Não foi possível verificar o correio
mail-loading = A carregar…
mail-folder-syncing = A sincronizar…
mail-folder-syncing-detail = As mensagens aparecem aqui quando a primeira sincronização da conta chegar a esta pasta.
mail-load-failed = Não foi possível carregar as mensagens
mail-load-failed-detail = Verifique se a conta tem ligação e tente outra vez.
mail-unavailable = O correio não está a funcionar
mail-unavailable-detail = Não foi possível contactar o serviço lys-mail.
mail-no-accounts = Nenhuma conta de correio
mail-no-accounts-detail = Adicione uma conta em Contas, nas Definições.
mail-empty-folder = Nenhuma mensagem
mail-empty-folder-detail = O correio que chega aqui ou é movido para aqui aparece nesta lista.
mail-empty-offline = { $account } está sem ligação, pelo que pode haver correio mais recente. Verifique a ligação de rede e tente novamente.
mail-empty-failed = { $account } não consegue receber o correio, pelo que pode haver mais recente. A barra lateral diz porquê.
mail-empty-sign-in = { $account } só recebe correio novo depois de iniciar sessão. Inicie sessão em Contas, nas Definições.
mail-search-empty = Nenhuma mensagem corresponde a “{ $terms }”
mail-search-empty-detail = Tente com menos palavras ou com outras.
mail-no-message = Nenhuma mensagem selecionada
mail-message-failed = Não foi possível mostrar a mensagem
mail-message-too-large = A mensagem é demasiado grande para ser mostrada
mail-message-gone = Esta mensagem já não existe
mail-envelope-from = De: { $who }
mail-envelope-to = Para: { $who }
mail-envelope-date = Data: { $when }
mail-envelope-subject = Assunto: { $subject }
mail-try-again = Tentar novamente
mail-open-settings = Abrir Definições
mail-settings-failed = Não foi possível abrir as Definições
mail-open-raw = Abrir mensagem bruta
mail-attachments = Anexos
mail-attachment-open = Abrir { $name } ({ $size })
mail-attachment-look = Vista rápida de { $name }
mail-attachment-failed = Não foi possível abrir { $name }

mail-action-failed = A ação falhou
mail-undo-failed = Não foi possível anular a ação
mail-marked-read = { $count ->
    [one] Uma mensagem marcada como lida
   *[other] { $count } mensagens marcadas como lidas
}
mail-marked-unread = { $count ->
    [one] Uma mensagem marcada como por ler
   *[other] { $count } mensagens marcadas como por ler
}
mail-flagged-done = { $count ->
    [one] Uma mensagem sinalizada
   *[other] { $count } mensagens sinalizadas
}
mail-unflagged-done = { $count ->
    [one] Retirada a sinalização de uma mensagem
   *[other] Retirada a sinalização de { $count } mensagens
}
mail-archived = { $count ->
    [one] Uma mensagem arquivada
   *[other] { $count } mensagens arquivadas
}
mail-trashed = { $count ->
    [one] Uma mensagem movida para a reciclagem
   *[other] { $count } mensagens movidas para a reciclagem
}
mail-moved = { $count ->
    [one] Uma mensagem movida
   *[other] { $count } mensagens movidas
}
mail-deleted = { $count ->
    [one] Uma mensagem eliminada
   *[other] { $count } mensagens eliminadas
}
mail-delete-title = { $count ->
    [one] Eliminar esta mensagem de vez?
   *[other] Eliminar { $count } mensagens de vez?
}
mail-delete-body = São retiradas do servidor e não podem ser recuperadas.
mail-delete = Eliminar
mail-move-title = Mover para uma pasta
mail-cancel = Cancelar
mail-undo = Anular
mail-search = Pesquisar no correio
mail-search-title = Pesquisa: { $terms }
mail-filters-focus = Filtrar mensagens
mail-filters-clear = Limpar filtros
mail-filter = Filtrar
mail-filter-all = Lidas e não lidas
mail-filter-any-time = Qualquer data
mail-view-flat-on = Mensagens uma a uma
mail-show-message = Abrir mensagem
mail-copy-address = Copiar endereço
mail-write-to = Nova mensagem para { $who }
mail-attachment-copy = Copiar { $name }
mail-copy-failed = Não foi possível copiar para a área de transferência
mail-filter-unread = Não lidas
mail-filter-read = Lidas
mail-filter-flagged = Sinalizadas
mail-filter-attachments = Com anexos
mail-filter-today = Hoje
mail-filter-week = Últimos 7 dias
mail-filter-older = Mais antigas
mail-filter-empty = Nenhuma mensagem corresponde aos filtros
mail-filter-empty-detail = Desative um filtro para ver mais.
mail-archive = Arquivar
mail-trash = Mover para a reciclagem
mail-toggle-read = Marcar como lida ou por ler
mail-toggle-flag = Sinalizar ou retirar a sinalização
mail-move = Mover para uma pasta…
mail-copy-link = Copiar ligação
mail-link-copied = Ligação copiada
mail-no-link = Esta mensagem foi enviada sem identificador, por isso nada lhe pode fazer ligação
mail-add-to-calendar = Adicionar ao calendário…
mail-make-todo = Criar uma tarefa…
mail-calendar-failed = Não foi possível abrir o Calendário
mail-more = Mais ações
mail-picked = { $count ->
    [one] Uma selecionada
   *[other] { $count } selecionadas
}
mail-mark-read = Marcar como lida
mail-mark-unread = Marcar como não lida
mail-flag = Sinalizar
mail-unflag = Retirar a sinalização
mail-select-all = Selecionar todas as mensagens
mail-select-also = Juntar ou retirar a mensagem do cursor
mail-select-none = Selecionar uma só mensagem
mail-move-nowhere = As contas destas mensagens não têm outra pasta em comum

mail-compose-new = Nova mensagem
mail-compose-title = Nova mensagem
mail-compose-text = Texto da mensagem
mail-compose-send = Enviar
mail-compose-send-tooltip = Enviar a mensagem
mail-compose-attach = Anexar
mail-compose-attach-tooltip = Anexar ficheiros
mail-compose-remove = Remover { $name }
mail-compose-show-inline = Mostrar { $name } no texto
mail-compose-cc-tooltip = Adicionar destinatários em Cc
mail-compose-bcc-tooltip = Adicionar destinatários em Bcc
mail-compose-suggestions = Endereços para { $field }
mail-compose-failed = Não foi possível abrir a mensagem
mail-compose-no-account = Adicione uma conta de correio nas Definições para escrever uma mensagem
mail-compose-attach-failed = Não foi possível anexar o ficheiro
mail-compose-bad-address = Verifique os endereços em { $field }
mail-compose-no-recipient = Adicione um destinatário
mail-compose-send-failed = Não foi possível enviar a mensagem
mail-compose-sent = Mensagem enviada
mail-compose-sent-incomplete = Mensagem enviada, mas nem tudo o que se seguiu correu bem
mail-compose-save-failed = Não foi possível guardar o rascunho
mail-compose-saved = Rascunho guardado
mail-compose-saving = A guardar…
mail-compose-discard-title = Descartar esta mensagem?
mail-compose-discard-body = A mensagem e o rascunho guardado são eliminados.
mail-compose-discard = Descartar
mail-compose-discard-tooltip = Eliminar a mensagem e o rascunho
mail-compose-close-tooltip = Guardar o rascunho e fechá-lo
mail-compose-too-large = Os anexos podem somar no máximo { $size }
mail-compose-forwarded = Mensagem reencaminhada
mail-compose-forward-attach = Anexar antes como ficheiro
mail-compose-forward-remove = Remover a mensagem reencaminhada
mail-compose-forward-removed = Mensagem reencaminhada removida
mail-format = Formatação
mail-format-bold = Negrito
mail-format-italic = Itálico
mail-format-underline = Sublinhado
mail-format-link = Ligação
mail-format-heading = Título
mail-format-bullets = Lista com marcas
mail-format-numbered = Lista numerada
mail-format-quote = Citação
mail-format-picture = Inserir imagens
mail-format-picture-attach = Anexar a imagem como ficheiro
mail-field-from = De
mail-field-to = Para
mail-field-cc = Cc
mail-field-bcc = Bcc
mail-field-subject = Assunto
mail-field-date = Data
mail-forward-header = -------- Mensagem reencaminhada --------
mail-reply-attribution = Em { $date }, { $name } escreveu:
mail-reply = Responder
mail-reply-all = Responder a todos
mail-forward = Reencaminhar

mail-delete-forever = Eliminar definitivamente
mail-view-toggle = Alternar entre conversas e mensagens
mail-sidebar-toggle = Mostrar ou ocultar a barra lateral
mail-sidebar-show = Mostrar a barra lateral
mail-sidebar-hide = Ocultar a barra lateral
mail-escape = Voltar a uma só mensagem ou fechar a barra lateral
mail-next-pane = Ir para o painel seguinte
mail-open-row = Abrir uma conversa ou conta
mail-close-row = Fechar uma conversa ou conta
mail-page-down = Deslocar a mensagem para baixo
mail-page-up = Deslocar a mensagem para cima
mail-accounts = Contas…
mail-shortcuts = Atalhos de teclado
mail-keys-messages = Mensagens
mail-keys-writing = Escrita
mail-keys-navigation = Navegação
mail-account-fold = Ocultar pastas
mail-account-unfold = Mostrar pastas
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc: { $who }
mail-header-reading = De { $who }, { $subject }, { $when }
mail-close = Fechar

