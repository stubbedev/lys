### lys-files

files-title = Ficheiros
files-new-tab = Novo separador
files-open = Abrir
files-open-in-new-tab = Abrir num novo separador
files-open-with = Abrir com
files-no-apps = Nenhuma app abre estes ficheiros
files-cut = Cortar
files-copy = Copiar
files-paste = Colar
files-rename = Mudar o nome
files-trash = Mover para o lixo
files-delete = Eliminar definitivamente
files-new-folder = Nova pasta
files-new-file = Novo ficheiro
files-folder-name = Nome da pasta
files-file-name = Nome do ficheiro
files-create = Criar
files-terminal = Abrir um terminal aqui
files-copy-path = Copiar caminho
files-properties = Propriedades
files-selection = Seleção
files-select-all = Selecionar tudo
files-select-none = Desmarcar tudo
files-restore = Restaurar
files-empty-trash = Esvaziar o lixo
files-undo = Anular
files-cancel = Cancelar
files-close = Fechar
files-close-running-title = { $count ->
    [one] Uma operação ainda está em curso
   *[other] { $count } operações ainda estão em curso
}
files-close-running-body = Fechar a janela cancela o que ainda não terminou.
files-keep-open = Manter aberta
files-stop-and-close = Cancelar e fechar
files-skip = Ignorar
files-keep-both = Manter ambos
files-replace = Substituir
files-conflict-title = { $name } já está em { $folder }
files-conflict-file = Substituir o ficheiro existente, manter ambos ou ignorar este?
files-conflict-folder = Substituir a pasta existente com tudo o que contém, manter ambas ou ignorar esta?
files-conflict-all = Fazer o mesmo em cada conflito
files-delete-title = { $count ->
    [one] Eliminar { $name } definitivamente?
   *[other] Eliminar { $count } itens definitivamente?
}
files-delete-body = Esta ação não pode ser anulada.
files-delete-no-trash-body = Uma localização de rede não tem lixo: os ficheiros são eliminados definitivamente. Esta ação não pode ser anulada.
files-delete-confirm = Eliminar
files-empty-title = Esvaziar o lixo?
files-progress-copy = A copiar { $done } de { $of }
files-progress-move = A mover { $done } de { $of }
files-progress-delete = A eliminar { $done } de { $of }
files-progress-trash = A mover { $done } de { $of } para o lixo
files-progress-empty = A esvaziar o lixo: { $done } de { $of }
files-progress-undo = A anular: { $done } de { $of }
files-progress-redo = A refazer: { $done } de { $of }
files-copy-failed = Não foi possível copiar todos os ficheiros
files-move-failed = Não foi possível mover todos os ficheiros
files-delete-failed = Não foi possível eliminar todos os ficheiros
files-trash-failed = Não foi possível mover todos os ficheiros para o lixo
files-empty-failed = Não foi possível esvaziar o lixo
files-undo-failed = Não foi possível anular a última alteração
files-redo-failed = Não foi possível refazer a alteração
files-extract-here = Extrair aqui
files-extract-to = Extrair para { $name }/
files-compress = Comprimir
files-progress-extract = A extrair { $name }
files-progress-compress = A comprimir para { $name }
files-extract-failed = Não foi possível extrair { $name }
files-extract-unsupported = { $name } está num formato que não pode ser extraído
files-extract-corrupt = { $name } está danificado e não foi extraído
files-extract-unsafe = { $name } escreveria fora da sua pasta e não foi extraído
files-extract-no-space = Não há espaço livre suficiente para extrair { $name }
files-extract-bomb = { $name } descomprime-se em muito mais do que contém e não foi extraído
files-compress-failed = Não foi possível criar { $name }
files-browse = Explorar o conteúdo
files-progress-browse = A abrir { $name }
files-extract = Extrair
files-password = Palavra-passe
files-password-title = { $name } está cifrado
files-password-wrong = A palavra-passe de { $name } está errada
files-password-body = Introduza a palavra-passe para o extrair.
files-restore-failed = Não foi possível restaurar todos os ficheiros
files-rename-failed = Não foi possível mudar o nome de { $name }
files-create-failed = Não foi possível criar { $name }
files-clipboard-failed = Não foi possível usar a área de transferência
files-paste-empty = Não há ficheiros para colar
files-nothing-to-undo = Não há nada para anular
files-nothing-to-redo = Não há nada para refazer
files-missing = { $path } não existe
files-open-failed = Não foi possível abrir { $name }
files-sent-back = { $name } foi guardado em { $server }
files-send-back-failed = Não foi possível guardar { $name } em { $server }
files-conflict-remote-title = { $name } mudou em { $server }
files-conflict-remote-body = Mudou lá desde que foi aberto. Substituí-lo pela versão guardada aqui ou manter a do servidor?
files-keep-server = Manter a do servidor
files-close-edits-title = { $count ->
    [one] Um ficheiro aberto de uma localização de rede ainda está aberto
   *[other] { $count } ficheiros abertos de localizações de rede ainda estão abertos
}
files-close-edits-body = Depois de fechar a janela, as alterações guardadas ficam neste computador e não são enviadas de volta.
files-open-with-failed = { $count ->
    [one] { $app } não conseguiu abrir { $name }
   *[other] { $app } não conseguiu abrir os { $count } itens
}
files-terminal-failed = Não foi possível abrir nenhum terminal
files-properties-failed = Não foi possível ler as propriedades
files-trashed = { $count ->
    [one] { $name } foi movido para o lixo
   *[other] { $count } itens foram movidos para o lixo
}
files-prop-title = { $count ->
    [one] { $name }
   *[other] { $count } itens
}
files-prop-name = Nome
files-prop-type = Tipo
files-prop-location = Localização
files-prop-size = Tamanho
files-prop-contents = { $size }, { $count ->
    [one] um item
   *[other] { $count } itens
}
files-prop-modified = Modificado
files-prop-permissions = Permissões
files-status-items = { $count ->
    [0] Nenhum item
    [one] Um item
   *[other] { $count } itens
}
files-status-selected = { $total ->
    [one] Um item selecionado
   *[other] { $count ->
        [one] Um de { $total } itens selecionado
       *[other] { $count } de { $total } itens selecionados
    }
}
files-status-size = { $selection } ({ $size })
files-reopen-tab = Reabrir separador fechado
files-close-tab = Fechar separador
