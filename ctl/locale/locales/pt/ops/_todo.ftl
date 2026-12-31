### lysctl todo

todo-summary = As tarefas e as suas listas
todo-param-todo = O nome ou o uid de uma tarefa
todo-label-todo = Tarefa
todo-label-due = Prazo
todo-label-list = Lista
todo-label-done = Feita
todo-empty = Não há nada para fazer.
todo-error-none-called = nenhuma tarefa se chama { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } tarefas chamam-se { $name }; indique uma delas pelo seu uid
    }

## list
todo-list = Listar as tarefas por fazer
todo-list-list = O nome da única lista a mostrar
todo-list-done = Listar antes as últimas tarefas feitas

## search
todo-search = Procurar tarefas pelas suas palavras
todo-search-words = As palavras a procurar
todo-search-empty = Nenhuma tarefa tem estas palavras.

## add
todo-create = Adicionar uma tarefa com palavras
todo-create-help = São entendidos um dia, uma hora, a repetição e !, !! ou !!! para a urgência.
todo-create-example = adicionar uma tarefa para segunda-feira
todo-create-words = O que fazer, e até quando
todo-create-list = A lista a que a adicionar; a habitual, se não for indicada

## edit
todo-edit = Alterar uma tarefa por fazer
todo-edit-help = Só muda o que for indicado. As palavras são lidas como as de uma tarefa nova: um dia, uma hora, a repetição e a urgência mudam isso, e o resto é o seu novo nome. Noutro dia mantém a sua hora.
todo-edit-example-1 = fazer com que uma tarefa seja para terça e mais urgente
todo-edit-example-2 = deixar uma tarefa sem prazo, noutra lista
todo-edit-words = O que deve mudar: um novo nome, um dia, uma hora
todo-edit-list = A lista para onde a mover, com as suas partes e todas as suas vezes
todo-edit-times = Que vezes de uma tarefa que se repete: esta, esta e as seguintes, ou todas

## done
todo-done = Marcar uma tarefa como feita

## reopen
todo-reopen = Voltar a pôr por fazer uma tarefa feita

## delete
todo-delete = Eliminar uma tarefa com as suas partes
todo-delete-confirm = Eliminar { $name }?
todo-delete-help = Uma tarefa que lhe foi atribuída num documento ou numa conversa só é eliminada se o original também puder ser eliminado.
todo-delete-originals = Eliminar também os originais das tarefas que lhe foram atribuídas num documento ou numa conversa, que não podem ser recuperados
todo-delete-originals-confirm = Eliminar { $name } e os originais, em documentos e conversas, do que lhe foi atribuído? Esses não podem ser recuperados.

## watch
todo-watch = Mostrar as tarefas por fazer, agora e quando mudarem
