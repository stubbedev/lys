launcher-placeholder-search = Pesquisar aplicações, janelas, ficheiros e mais
launcher-placeholder-filter = Filtrar
launcher-placeholder-characters = Pesquise caracteres pelo nome, ou escreva U+2192
launcher-placeholder-query = Pesquisar por
launcher-actions-placeholder = Pesquisar ações
launcher-marked-title = { $count ->
    [one] Um ficheiro marcado
   *[other] { $count } ficheiros marcados
}
launcher-section-answer = Resposta
launcher-section-recent = Recentes
launcher-section-apps = Aplicações
launcher-section-windows = Janelas abertas
launcher-section-commands = Comandos
launcher-section-links = Ligações
launcher-section-browser = Navegador
launcher-section-settings = Definições
launcher-section-files = Ficheiros
launcher-section-clipboard = Área de transferência
launcher-section-emoji = Emoji
launcher-section-characters = Caracteres
launcher-section-vault = Cofre
launcher-section-web = Web
launcher-failed = { $what } falhou
launcher-files-show-failed = Não foi possível mostrar { $what } no gestor de ficheiros
launcher-no-terminal = Nenhum emulador de terminal para executar { $what }
launcher-action-open = Abrir
launcher-action-run = Executar
launcher-action-run-in-terminal = Executar no terminal
launcher-action-type = Inserir
launcher-action-copy = Copiar
launcher-action-paste = Colar
launcher-action-copy-url = Copiar URL
launcher-action-copy-name = Copiar nome
launcher-action-copy-code-point = Copiar ponto de código
launcher-action-copy-html-entity = Copiar entidade HTML
launcher-action-type-skin-tone = Escrever { $emoji } ({ $tone })
launcher-skin-tone-light = tom de pele claro
launcher-skin-tone-medium-light = tom de pele médio-claro
launcher-skin-tone-medium = tom de pele médio
launcher-skin-tone-medium-dark = tom de pele médio-escuro
launcher-skin-tone-dark = tom de pele escuro
launcher-skin-tone-not-saved = Nada foi escrito: não foi possível guardar o tom de pele
launcher-action-copy-title = Copiar título
launcher-action-copy-path = Copiar caminho
launcher-action-copy-result = Copiar resultado
launcher-action-copy-number = Copiar número
launcher-action-copy-equation = Copiar equação
launcher-action-copy-command = Copiar comando
launcher-action-continue = Continuar com o resultado
launcher-action-reveal = Mostrar na pasta
launcher-action-open-terminal-here = Abrir terminal aqui
launcher-action-switch-window = Mudar para a janela
launcher-action-close-window = Fechar janela
launcher-action-forget = Esquecer
launcher-action-clear-unpinned = Limpar não afixados
launcher-action-pin = Afixar
launcher-action-unpin = Desafixar
launcher-window-on-workspace = { $class } na área de trabalho { $workspace }
launcher-preview-title = Título
launcher-preview-app = Aplicação
launcher-preview-workspace = Área de trabalho
launcher-preview-type = Tipo
launcher-preview-size = Tamanho
launcher-web-search = Pesquisar “{ $query }” em { $engine }
launcher-shell-subtitle = Comando da shell
launcher-answer-currency-source = { $amount } { $from } em { $to } · BCE, { $date }
launcher-answer-day-offset = { $time } ({ $sign }{ $days ->
    [one] { $days } dia
    [many] { $days } dias
   *[other] { $days } dias
})
launcher-answer-currency-stale = { $source } ({ $days ->
    [one] com { $days } dia
    [many] com { $days } dias
   *[other] com { $days } dias
})
launcher-answer-time-place = { $day } em { $place }
launcher-answer-days = { $days ->
    [one] { $days } dia
    [many] { $days } dias
   *[other] { $days } dias
}
launcher-system-lock = Bloquear ecrã
launcher-system-suspend = Suspender
launcher-system-logout = Terminar sessão
launcher-system-reboot = Reiniciar
launcher-system-shutdown = Encerrar
launcher-system-confirm = Prima Enter para { $what }, Esc para voltar.
launcher-settings-subtitle = Página de definições
launcher-setting-subtitle = Definição em { $page }
launcher-clipboard-gone = Essa entrada já saiu do histórico da área de transferência
launcher-clipboard-pinned-full = Não há mais espaço para entradas afixadas
launcher-clipboard-pin-failed = Não foi possível afixar a entrada
launcher-clipboard-unpin-failed = Não foi possível desafixar a entrada
launcher-clipboard-pinned = Afixado
launcher-clipboard-image = Imagem · { $mime } · { $size }
launcher-clipboard-other = { $mime } · { $size }
launcher-clipboard-no-files = Nenhum ficheiro
launcher-clipboard-files = { $count ->
    [one] { $names } ({ $count } ficheiro)
   *[other] { $names } ({ $count } ficheiros)
}
launcher-clipboard-prompt = área de transferência
launcher-clipboard-unsupported = Sem histórico da área de transferência: o compositor não suporta wlr-data-control.
launcher-picker-clipboard = Histórico da área de transferência
launcher-picker-emoji = Seletor de emoji
launcher-picker-characters = Caracteres Unicode
launcher-picker-vault = Cofre do Bitwarden
launcher-picker-bookmarks = Marcadores do navegador
launcher-picker-visited = Sites mais visitados
launcher-picker-processes = Terminar processo
launcher-script-argument-required = { $name } é obrigatório
launcher-footer-select = Selecionar
launcher-footer-actions = Ações
launcher-footer-complete = Completar
launcher-footer-quick-look = Vista rápida
launcher-footer-back = Voltar
launcher-footer-close = Fechar
launcher-process-subtitle = { $memory } · PID { $pid }
launcher-process-end = Terminar { $name }
launcher-process-force = Forçar saída de { $name }
launcher-control-dnd-on = Ativar Não incomodar
launcher-control-dnd-off = Desativar Não incomodar
launcher-control-wifi-on = Ligar Wi-Fi
launcher-control-wifi-off = Desligar Wi-Fi
launcher-control-bluetooth-on = Ligar Bluetooth
launcher-control-bluetooth-off = Desligar Bluetooth
launcher-control-audio = Mudar o áudio para { $device }
launcher-control-audio-subtitle = Saída de áudio
launcher-control-play = Reproduzir multimédia
launcher-control-pause = Pausar multimédia
launcher-control-next = Faixa seguinte
launcher-control-previous = Faixa anterior
launcher-control-screenshot-region = Capturar região
launcher-control-screenshot-output = Capturar ecrã
launcher-control-screenshot-window = Capturar janela
launcher-control-record-start = Iniciar gravação
launcher-control-record-stop = Parar gravação
launcher-control-pick-color = Escolher cor
launcher-control-screenshot-text = Copiar texto do ecrã
launcher-control-screenshot-qr = Ler código QR
launcher-control-color-copied = Copiado: { $color }
launcher-control-wallpaper = Escolher imagem de fundo
launcher-wallpaper-title = Imagem de fundo
launcher-wallpaper-placeholder = Filtrar imagens de fundo
launcher-wallpaper-set-on = Definir em { $monitor }
launcher-wallpaper-set-all = Definir em todos os ecrãs
launcher-wallpaper-every-display = todos os ecrãs
launcher-wallpaper-none = Sem imagens nas pastas de imagens de fundo
launcher-wallpaper-no-match = Nenhuma imagem de fundo corresponde
launcher-wallpaper-not-saved = A imagem de fundo é apresentada, mas não foi guardada
launcher-emoji-none = Nenhuma tabela de emoji disponível
launcher-emoji-no-match = Nenhum emoji corresponde
launcher-section-mail = Correio
launcher-picker-unread-mail = Correio não lido
launcher-mail-compose = Escrever mensagem
launcher-mail-write-to = Escrever para { $address }
launcher-mail-new-message = Nova mensagem
launcher-placeholder-recipient = Nome ou endereço do destinatário
launcher-mail-unread = Não lido
launcher-mail-from = De
launcher-mail-date = Data
launcher-mail-account = Conta
launcher-mail-gone = Essa mensagem já não existe
launcher-mail-client-missing = O cliente de correio, lys-mail, não está instalado
launcher-mail-client-failed = Não foi possível contactar o cliente de correio
launcher-mail-archived = Arquivado
launcher-mail-trashed = Movido para o lixo
launcher-mail-marked-read = Marcado como lido
launcher-mail-marked-unread = Marcado como não lido
launcher-mail-flagged = Sinalizado
launcher-mail-unflagged = Sinalização removida
launcher-mail-undo = Anular
launcher-mail-attachments-title = Anexos de { $subject }
launcher-action-open-in-mail = Abrir no Correio
launcher-action-reply = Responder
launcher-action-reply-all = Responder a todos
launcher-action-forward = Reencaminhar
launcher-action-archive = Arquivar
launcher-action-trash = Mover para o lixo
launcher-action-mark-read = Marcar como lido
launcher-action-mark-unread = Marcar como não lido
launcher-action-flag = Sinalizar
launcher-action-unflag = Remover sinalização
launcher-action-attachments = Anexos
launcher-action-send-by-mail = Enviar por correio
