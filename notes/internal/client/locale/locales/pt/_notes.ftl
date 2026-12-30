notes-title = Notas
notes-text = Texto da nota
notes-untitled = Nota sem título
notes-no-more-text = Sem mais texto

notes-places = Pastas e etiquetas
notes-list = Notas
notes-all = Todas as notas
notes-today = Hoje
notes-pinned-list = Fixadas
notes-folders = Pastas
notes-tags = Etiquetas
notes-top-folder = Sem pasta
notes-found = Resultados
notes-count =
    { $count ->
        [one] { $count } nota
       *[other] { $count } notas
    }
notes-where = { $folder } · { $when }
notes-is-pinned = fixada

notes-new = Nova nota
notes-new-from-template = Nova nota a partir de modelo
notes-make-template = Guardar como modelo
notes-template-made = “{ $title }” é agora um modelo
notes-small-window = Abrir numa janela pequena
notes-pin = Fixar ou soltar
notes-pinned = Nota fixada
notes-unpinned = Nota solta
notes-move = Mover para pasta…
notes-moved = Movida para “{ $folder }”
notes-copy-link = Copiar ligação
notes-link-copied = Ligação copiada
notes-link-not-copied = Não foi possível copiar a ligação
notes-delete = Eliminar nota
notes-deleted = Nota movida para o lixo
notes-undo = Anular
notes-redo = Refazer
notes-undo-gone = Já não há nada para anular
notes-undo-failed = Não foi possível anular a alteração
notes-more-actions = Mais

notes-copy = Copiar
notes-copied = Nota copiada
notes-not-copied = Não foi possível copiar a nota
notes-copy-formatted = Copiar como texto formatado
notes-copy-markdown = Copiar como Markdown
notes-export = Exportar
notes-exported = Exportada para “{ $name }”
notes-exported-without = Exportada para “{ $name }” sem { $pictures }
notes-export-taken = “{ $folder }” já tem outras imagens com estes nomes
notes-export-failed = Não foi possível exportar a nota
notes-export-pdf = PDF
notes-export-page = Página Web
notes-export-markdown = Markdown

notes-versions = Histórico
notes-versions-close = Fechar o histórico
notes-versions-failed = Não foi possível ler o histórico
notes-no-versions = Ainda nada foi guardado desta nota
notes-version-now = Agora
notes-version-first = Primeira versão
notes-version-changed =
    { $count ->
        [0] Só a pontuação mudou
        [one] { $count } palavra alterada
       *[other] { $count } palavras alteradas
    }
notes-version-shown = Mostrada: { $version }
notes-show-changes = Mostrar alterações
notes-restore = Restaurar
notes-restored = Restaurada como estava: { $when }
notes-version-gone = Esta versão já não existe

notes-add-todo = Adicionar ao calendário
notes-show-person = Mostrar quem é
notes-offer-todo = Adicionar ao calendário: { $when }
notes-todo-added = Adicionada às suas tarefas
notes-mention-days = Dias
notes-mention-people = Pessoas
notes-mention-events = Eventos
notes-mention-todos = Tarefas
notes-mention-notes = Notas
notes-remind-me = Lembrar-me: { $when }
notes-reminder-added = Será lembrado: { $when }
notes-todo-not-added = Não foi possível adicionar a tarefa ao calendário

notes-use-page-title = Usar o título da página
notes-show-page-card = Mostrar como cartão com o título da página
notes-linked-from = Ligada a partir de
notes-open-note = Abrir “{ $title }”

notes-search = Procurar em todas as notas
notes-find-here = Procurar nesta nota
notes-find-next = Resultado seguinte
notes-find-previous = Resultado anterior
notes-find-close = Fechar a procura
notes-find-match = { $match } de { $matches }
notes-find-none = Não encontrado
notes-replace-with = Substituir por
notes-replace = Substituir
notes-replace-all = Substituir tudo
notes-replaced = { $count ->
    [one] { $count } substituído
   *[other] { $count } substituídos
}

notes-new-folder = Nova pasta
notes-new-folder-in = Nova pasta em “{ $folder }”
notes-rename-folder = Mudar o nome da pasta
notes-delete-folder = Eliminar pasta
notes-create = Criar
notes-rename = Mudar nome
notes-folder-made = Pasta “{ $folder }” criada
notes-folder-renamed = A pasta chama-se agora “{ $folder }”
notes-folder-deleted = Pasta “{ $folder }” movida para o lixo
notes-refused-name = Uma pasta não pode ter este nome
notes-refused-hidden = Um nome começado por ponto esconderia a pasta
notes-refused-long = O nome é demasiado longo
notes-refused-exists = Já existe uma com este nome
notes-refused-itself = Uma pasta não pode estar dentro de si mesma
notes-refused-gone = A pasta já não existe
notes-refused-picture = Nessa pasta já há outra imagem com o mesmo nome

notes-none = Ainda não há notas
notes-none-detail = O que escrever fica aqui em ficheiros Markdown simples.
notes-none-today = Nada escrito hoje
notes-none-today-detail = As notas que alterar hoje aparecem aqui.
notes-none-pinned = Não há notas fixadas
notes-none-pinned-detail = Fixe uma nota com { $key } para a encontrar aqui.
notes-none-tagged = Não há notas com esta etiqueta
notes-none-tagged-detail = Escreva #etiqueta em qualquer parte de uma nota.
notes-none-in-folder = Esta pasta está vazia
notes-none-in-folder-detail = Arraste notas para a pasta para as mover para aqui.
notes-nothing-found = Nada encontrado
notes-nothing-found-detail = Nenhuma nota tem todas estas palavras.
notes-none-open = Nenhuma nota aberta
notes-none-open-detail = Escolha uma, ou prima { $key } para começar outra.

notes-not-saved = Ainda não guardada; será tentado de novo
notes-gone = A nota desapareceu; uma alteração trá-la de volta
notes-gone-elsewhere = A nota já não existe
notes-both-kept = Também foi alterada noutro lado: ficam ambas, e esta é agora uma nota à parte
notes-picture-not-kept = Não foi possível guardar a imagem com a nota
notes-no-page-title = Não foi possível ler o título da página
notes-link-refused = As ligações deste tipo não se abrem a partir de uma nota
notes-file-program = O ficheiro é um programa, por isso não foi aberto
notes-file-outside = O ficheiro está fora da pasta das notas, por isso não foi aberto
notes-file-gone = O ficheiro já não está lá
notes-file-failed = Não foi possível abrir o ficheiro
notes-show-in-files = Mostrar em Ficheiros
notes-read-failed = Não foi possível ler as notas
notes-read-failed-detail = Estão a salvo na sua pasta. Volte a lê-las daqui a pouco.
notes-change-failed = A alteração não foi feita
notes-try-again = Tentar de novo
notes-cancel = Cancelar
notes-close = Fechar

notes-icon = Ícone…
notes-icon-add = Adicionar ícone
notes-icon-change = Alterar o ícone
notes-icon-search = Pesquisar ícones
notes-icon-emoji = Emoji
notes-icon-symbols = Ícones
notes-icon-remove = Remover
notes-icon-given = A nota tem um ícone
notes-icon-removed = O ícone foi removido
notes-write-here = Escreva, ou pressione / para mais

notes-meeting-note = Nota de reunião
notes-meeting = Reunião
notes-meeting-people = Com:
notes-meeting-agenda = Ordem de trabalhos
notes-meeting-notes = Notas
notes-meeting-todos = A fazer

notes-settings = Definições…
notes-settings-failed = Não foi possível abrir as Definições
notes-shortcuts = Atalhos de teclado
notes-keys-notes = Notas
notes-keys-find = Procurar
notes-keys-folders = Pastas
notes-keys-window = Janela
notes-sidebar-toggle = Mostrar ou ocultar a barra lateral
notes-sidebar-show = Mostrar barra lateral
notes-sidebar-hide = Ocultar barra lateral
notes-sidebar-close = Fechar a barra lateral
notes-sidebar-width = Largura da barra lateral
notes-alone-toggle = Só a nota, ou também a lista
notes-list-show = Mostrar a lista
notes-list-hide = Mostrar só a nota
notes-list-width = Largura da lista
notes-back = Voltar à lista
notes-next-pane = Painel seguinte
notes-read-again = Ler as notas de novo
