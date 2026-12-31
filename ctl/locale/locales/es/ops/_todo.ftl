### lysctl todo

todo-summary = Las tareas y sus listas
todo-param-todo = El nombre o el uid de una tarea
todo-label-todo = Tarea
todo-label-due = Vence
todo-label-list = Lista
todo-label-done = Hecha
todo-empty = No hay nada que hacer.
todo-error-none-called = ninguna tarea se llama { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } tareas se llaman { $name }; nombre una de ellas por su uid
    }

## list
todo-list = Listar las tareas pendientes
todo-list-list = El nombre de la única lista que mostrar
todo-list-done = Listar en su lugar las últimas tareas hechas

## search
todo-search = Buscar tareas por sus palabras
todo-search-words = Las palabras que buscar
todo-search-empty = Ninguna tarea tiene estas palabras.

## add
todo-create = Añadir una tarea con palabras
todo-create-help = Se entienden un día, una hora, cómo se repite y !, !! o !!! para su urgencia.
todo-create-example = añadir una tarea que vence el lunes
todo-create-words = Qué hacer, y para cuándo
todo-create-list = La lista a la que añadirla; la habitual si no se indica

## edit
todo-edit = Cambiar una tarea pendiente
todo-edit-help = Solo cambia lo que se indica. Las palabras se leen como las de una tarea nueva: un día, una hora, cómo se repite y su urgencia cambian eso, y el resto es su nuevo nombre. En otro día conserva su hora.
todo-edit-example-1 = hacer que una tarea venza el martes y sea más urgente
todo-edit-example-2 = dejar una tarea sin fecha, en otra lista
todo-edit-words = Qué debe ser otro: un nombre nuevo, un día, una hora
todo-edit-list = La lista a la que moverla, con sus partes y todas sus veces
todo-edit-times = Qué veces de una tarea periódica: esta, esta y las siguientes, o todas

## done
todo-done = Marcar una tarea como hecha

## reopen
todo-reopen = Volver a dejar pendiente una tarea hecha

## delete
todo-delete = Eliminar una tarea con sus partes
todo-delete-confirm = ¿Eliminar { $name }?
todo-delete-help = Una tarea que se le asignó en un documento o un chat solo se elimina si también se puede eliminar su original.
todo-delete-originals = Eliminar también los originales de las tareas que se le asignaron en un documento o un chat, que no se pueden recuperar
todo-delete-originals-confirm = ¿Eliminar { $name } y los originales en documentos y chats de lo que se le asignó? Esos no se pueden recuperar.

## watch
todo-watch = Mostrar las tareas pendientes, ahora y cuando cambien
