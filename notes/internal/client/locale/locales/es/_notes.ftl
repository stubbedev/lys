notes-title = Notas
notes-text = Texto de la nota
notes-untitled = Nota sin título
notes-no-more-text = No hay más texto

notes-places = Carpetas y etiquetas
notes-list = Notas
notes-all = Todas las notas
notes-today = Hoy
notes-pinned-list = Fijadas
notes-folders = Carpetas
notes-tags = Etiquetas
notes-top-folder = Sin carpeta
notes-found = Resultados
notes-count =
    { $count ->
        [one] { $count } nota
       *[other] { $count } notas
    }
notes-where = { $folder } · { $when }
notes-is-pinned = fijada

notes-new = Nota nueva
notes-new-from-template = Nota nueva desde plantilla
notes-make-template = Guardar como plantilla
notes-template-made = «{ $title }» ya es una plantilla
notes-small-window = Abrir en una ventana pequeña
notes-pin = Fijar o soltar
notes-pinned = Nota fijada
notes-unpinned = Nota soltada
notes-move = Mover a carpeta…
notes-moved = Movida a «{ $folder }»
notes-copy-link = Copiar enlace
notes-link-copied = Enlace copiado
notes-link-not-copied = No se pudo copiar el enlace
notes-delete = Eliminar nota
notes-deleted = Nota movida a la papelera
notes-undo = Deshacer
notes-redo = Rehacer
notes-undo-gone = No queda nada que deshacer
notes-undo-failed = No se pudo deshacer el cambio
notes-more-actions = Más

notes-copy = Copiar
notes-copied = Nota copiada
notes-not-copied = No se pudo copiar la nota
notes-copy-formatted = Copiar como texto con formato
notes-copy-markdown = Copiar como Markdown
notes-export = Exportar
notes-exported = Exportada a «{ $name }»
notes-exported-without = Exportada a «{ $name }» sin { $pictures }
notes-export-taken = «{ $folder }» ya tiene otras imágenes con estos nombres
notes-export-failed = No se pudo exportar la nota
notes-export-pdf = PDF
notes-export-page = Página web
notes-export-markdown = Markdown

notes-versions = Historial
notes-versions-close = Cerrar el historial
notes-versions-failed = No se pudo leer el historial
notes-no-versions = Aún no se ha guardado nada de esta nota
notes-version-now = Ahora
notes-version-first = Primera versión
notes-version-changed =
    { $count ->
        [0] Solo cambió la puntuación
        [one] { $count } palabra cambiada
       *[other] { $count } palabras cambiadas
    }
notes-version-shown = Se muestra: { $version }
notes-show-changes = Mostrar cambios
notes-restore = Restaurar
notes-restored = Restaurada como estaba: { $when }
notes-version-gone = Esta versión ya no está

notes-add-todo = Añadir al calendario
notes-show-person = Mostrar quién es
notes-offer-todo = Añadir al calendario: { $when }
notes-todo-added = Añadida a tus tareas
notes-mention-days = Días
notes-mention-people = Personas
notes-mention-events = Eventos
notes-mention-todos = Tareas
notes-mention-notes = Notas
notes-remind-me = Recordármelo: { $when }
notes-reminder-added = Se te recordará: { $when }
notes-todo-not-added = No se pudo añadir la tarea al calendario

notes-use-page-title = Usar el título de la página
notes-show-page-card = Mostrar como tarjeta con el título de la página
notes-linked-from = Enlazada desde
notes-open-note = Abrir «{ $title }»

notes-search = Buscar en todas las notas
notes-find-here = Buscar en esta nota
notes-find-next = Siguiente coincidencia
notes-find-previous = Coincidencia anterior
notes-find-close = Cerrar la búsqueda
notes-find-match = { $match } de { $matches }
notes-find-none = Sin resultados
notes-replace-with = Reemplazar por
notes-replace = Reemplazar
notes-replace-all = Reemplazar todo
notes-replaced = { $count ->
    [one] { $count } reemplazada
   *[other] { $count } reemplazadas
}

notes-new-folder = Carpeta nueva
notes-new-folder-in = Carpeta nueva en «{ $folder }»
notes-rename-folder = Cambiar nombre de la carpeta
notes-delete-folder = Eliminar carpeta
notes-create = Crear
notes-rename = Cambiar nombre
notes-folder-made = Carpeta «{ $folder }» creada
notes-folder-renamed = La carpeta ahora se llama «{ $folder }»
notes-folder-deleted = Carpeta «{ $folder }» movida a la papelera
notes-refused-name = Una carpeta no puede llamarse así
notes-refused-hidden = Un nombre que empieza por un punto ocultaría la carpeta
notes-refused-long = El nombre es demasiado largo
notes-refused-exists = Ya hay una con este nombre
notes-refused-itself = Una carpeta no puede estar dentro de sí misma
notes-refused-gone = La carpeta ya no está
notes-refused-picture = En esa carpeta ya hay otra imagen con el mismo nombre

notes-none = Aún no hay notas
notes-none-detail = Lo que escribas se guarda aquí en archivos Markdown.
notes-none-today = Hoy no se ha escrito nada
notes-none-today-detail = Aquí aparecen las notas que cambies hoy.
notes-none-pinned = No hay notas fijadas
notes-none-pinned-detail = Fija una nota con { $key } para encontrarla aquí.
notes-none-tagged = No hay notas con esta etiqueta
notes-none-tagged-detail = Escribe #etiqueta en cualquier parte de una nota.
notes-none-in-folder = Esta carpeta está vacía
notes-none-in-folder-detail = Arrastra notas a la carpeta para moverlas aquí.
notes-nothing-found = No se encontró nada
notes-nothing-found-detail = Ninguna nota tiene todas estas palabras.
notes-none-open = No hay ninguna nota abierta
notes-none-open-detail = Elige una, o pulsa { $key } para empezar otra.

notes-not-saved = Aún sin guardar; se volverá a intentar
notes-gone = La nota ya no está; un cambio la recupera
notes-gone-elsewhere = La nota ya no está
notes-both-kept = También cambió en otro lugar: se conservan ambas, y esta es ahora una nota aparte
notes-picture-not-kept = No se pudo guardar la imagen con la nota
notes-no-page-title = No se pudo leer el título de la página
notes-link-refused = Los enlaces de este tipo no se abren desde una nota
notes-file-program = El archivo es un programa, así que no se abrió
notes-file-outside = El archivo está fuera de la carpeta de notas, así que no se abrió
notes-file-gone = El archivo ya no está
notes-file-failed = No se pudo abrir el archivo
notes-show-in-files = Mostrar en Archivos
notes-read-failed = No se pudieron leer las notas
notes-read-failed-detail = Están a salvo en su carpeta. Vuelve a leerlas en un momento.
notes-change-failed = El cambio no se hizo
notes-try-again = Reintentar
notes-cancel = Cancelar
notes-close = Cerrar

notes-icon = Icono…
notes-icon-add = Añadir icono
notes-icon-change = Cambiar el icono
notes-icon-search = Buscar iconos
notes-icon-emoji = Emoji
notes-icon-symbols = Iconos
notes-icon-remove = Quitar
notes-icon-given = La nota tiene un icono
notes-icon-removed = El icono se ha quitado
notes-write-here = Escribe, o pulsa / para más

notes-meeting-note = Nota de reunión
notes-meeting = Reunión
notes-meeting-people = Con:
notes-meeting-agenda = Orden del día
notes-meeting-notes = Notas
notes-meeting-todos = Tareas

notes-settings = Ajustes…
notes-settings-failed = No se pudieron abrir los Ajustes
notes-shortcuts = Atajos de teclado
notes-keys-notes = Notas
notes-keys-find = Buscar
notes-keys-folders = Carpetas
notes-keys-window = Ventana
notes-sidebar-toggle = Mostrar u ocultar la barra lateral
notes-sidebar-show = Mostrar barra lateral
notes-sidebar-hide = Ocultar barra lateral
notes-sidebar-close = Cerrar la barra lateral
notes-sidebar-width = Ancho de la barra lateral
notes-alone-toggle = Solo la nota, o también la lista
notes-list-show = Mostrar la lista
notes-list-hide = Mostrar solo la nota
notes-list-width = Ancho de la lista
notes-back = Volver a la lista
notes-next-pane = Panel siguiente
notes-read-again = Volver a leer las notas
