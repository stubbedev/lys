## Mail: the actions on a message and the new-mail notification
mail-mark-read = Marcar como lido
mail-archive = Arquivar
mail-open = Abrir no Correio
mail-notification-arrived = { $new ->
    [one] { $new } mensagem nova
    [many] { $new } de mensagens novas
   *[other] { $new } mensagens novas
} ({ $count ->
    [one] { $count } por ler
    [many] { $count } por ler
   *[other] { $count } por ler
})
mail-notification-open = Abrir
mail-notification-look = Vista rápida
