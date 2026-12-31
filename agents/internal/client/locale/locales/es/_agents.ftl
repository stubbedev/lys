agents-title = Agentes
agents-sessions = Proyectos y sesiones
agents-untitled = Sesión nueva
agents-works = Trabajando
agents-waits = Le espera
agents-failed = Falló
agents-finished = Terminado
agents-new = Sesión nueva
agents-new-in = Sesión nueva en { $project }
agents-open-project = Abrir un proyecto…
agents-choose-project = Elija la carpeta de un proyecto
agents-search = Buscar sesiones
agents-first = Comenzar la primera sesión
agents-more = Mostrar más
agents-nothing-found = No se encontró nada
agents-nothing-found-detail = Ninguna sesión tiene estas palabras en su título.
agents-no-project-open = Abra un proyecto
agents-no-project-open-detail = Un proyecto es una carpeta en la que trabajan los agentes. Sus sesiones aparecen aquí.
agents-none-open = Ninguna sesión abierta
agents-none-open-detail = Elija una o pulse { $key } para comenzar otra.
agents-lost = El servicio de los agentes no responde. Se vuelve a intentar.
agents-read-failed = No se pudieron leer las sesiones
agents-find-failed = Esa sesión no existe
agents-begin-failed = No se pudo comenzar la sesión
agents-no-project = Esto no es una carpeta
agents-open-failed = No se pudo abrir el proyecto
agents-try-again = Reintentar
agents-undo = Deshacer
agents-cancel = Cancelar
agents-close = Cerrar
agents-open = Abrir
agents-shortcuts = Atajos de teclado
agents-keys-sessions = Sesiones
agents-keys-window = Ventana
agents-next-session = Sesión siguiente
agents-previous-session = Sesión anterior
agents-sidebar-toggle = Mostrar u ocultar la barra lateral
agents-sidebar-show = Mostrar barra lateral
agents-sidebar-hide = Ocultar barra lateral
agents-sidebar-close = Cerrar la barra lateral
agents-sidebar-width = Ancho de la barra lateral
agents-next-pane = Panel siguiente
agents-copy-code = Copiar código
agents-copy-failed = No se ha podido copiar
agents-earlier = Mostrar lo anterior
agents-earlier-failed = No se ha podido leer lo anterior
agents-thinking = Pensando…
agents-thought = Ha pensado
agents-thought-for = Ha pensado durante { $time }
agents-retrying = El modelo no ha respondido ({ $why }). Se vuelve a intentar.
agents-folding = Resumiendo el principio de la sesión para hacer sitio
agents-stopped = Detenido
agents-stopped-length = La respuesta se corta aquí: ha llegado a la longitud máxima.
agents-stopped-declined = El modelo no ha querido continuar.
agents-stopped-interrupted = Interrumpido aquí porque el servicio terminó.
agents-peer-said = De la sesión «{ $session }»
agents-picture = Imagen
agents-file = Archivo { $name }
agents-call-runs = en curso
agents-call-never = no se ha ejecutado
agents-call-denied = denegado
agents-call-cancelled = detenido
agents-call-unknown = resultado desconocido
agents-call-exit = estado de salida { $status }
agents-call-empty = No hay nada más.
agents-ran-by-user = ejecutado por usted
agents-hook-refused = El hook { $hook } lo ha rechazado: { $text }
agents-hook-halted = El hook { $hook } ha terminado el trabajo: { $text }
agents-hook-told = El hook { $hook } dice: { $text }
agents-hook-failed = El hook { $hook } ha fallado: { $text }
agents-conversation = Conversación
agents-rename = Cambiar el nombre
agents-renamed = Ahora se llama «{ $session }»
agents-delete = Eliminar
agents-deleted = Se eliminó «{ $session }»
agents-redo = Rehacer
agents-undo-failed = No se pudo deshacer
agents-change-failed = No se pudo cambiar
agents-keys-write = Escribir
agents-field = Mensaje
agents-send = Enviar
agents-new-line = Línea nueva
agents-stop = Detener
agents-stop-failed = No se pudo detener
agents-send-failed = No se envió: { $why }
agents-no-model = No hay ningún modelo configurado. Añada un proveedor de IA en los ajustes.
agents-model = Modelo
agents-queued = Espera a que el modelo llegue a ello
agents-queued-still = No se envió antes de que terminara el servicio
agents-queued-from = De «{ $session }»: { $text }
agents-go-on = Continuar
agents-take-back = Recuperar
agents-take-back-failed = No se pudo recuperar
agents-add-files = Añadir archivos
agents-remove-file = Quitar { $name }
agents-too-many-files = Un mensaje lleva como máximo { $count } archivos.
agents-file-unread = No se pudo leer un archivo.
agents-offered = Comandos y archivos
agents-offers-failed = No se pudo leer lo que se puede poner aquí.
agents-to-ask = Ir a lo que se pregunta
agents-more-asked = { $count ->
    [one] Después espera otra pregunta
   *[other] Después esperan otras { $count } preguntas
}
agents-asked-by = Lo pregunta el agente «{ $agent }».
agents-asked-for = Lo pidió la sesión «{ $session }», no usted.
agents-ask-run = ¿Ejecutar este comando?
agents-ask-folder = En la carpeta { $folder }
agents-ask-change = ¿Cambiar { $path }?
agents-ask-do = ¿Permitir esto?
agents-ask-questions = Algunas preguntas
agents-ask-password = Un programa pide una contraseña
agents-ask-password-about = Lo que escriba no se muestra y solo llega a este programa. El agente nunca lo ve.
agents-ask-password-guessed = Es una suposición. Si el programa no pide una contraseña, el agente puede escribir aquí por sí mismo.
agents-no-password = No es una contraseña
agents-exact = Qué hace exactamente
agents-diff-none = El texto queda como está.
agents-diff-large = El cambio es demasiado grande para mostrarlo aquí: se añaden { $added } líneas y se quitan { $removed }.
agents-once = Permitir una vez
agents-always-project = Siempre para este proyecto
agents-always-agent = Siempre para este agente
agents-always-peer = Siempre para esta sesión
agents-always-allows = «{ $button }» permite desde ahora, sin preguntar:
agents-deny = Denegar
agents-answer-failed = La respuesta no llegó
agents-answer = Responder
agents-no-answer = Omitir
agents-yes = Sí
agents-no = No
agents-open-page = Abrir { $host }
agents-allowed = Lo que siempre se permite…
agents-allowed-in = Siempre permitido en { $project }
agents-allowed-none = Nada todavía. Lo que permita siempre para este proyecto aparece aquí.
agents-allowed-failed = No se pudo leer lo que siempre se permite
agents-ask-again = Volver a preguntar
agents-effort = Esfuerzo
agents-effort-default = Predeterminado
agents-effort-default-detail = Lo que el modelo hace por sí mismo
agents-effort-none = Ninguno
agents-effort-none-detail = Responde al momento, para lo más sencillo
agents-effort-minimal = Mínimo
agents-effort-minimal-detail = Rápido y barato, para cambios pequeños
agents-effort-low = Bajo
agents-effort-low-detail = Ágil, para tareas claras
agents-effort-medium = Medio
agents-effort-medium-detail = Tarda algo, bueno para casi todo
agents-effort-high = Alto
agents-effort-high-detail = Más lento y más caro, para problemas difíciles
agents-effort-xhigh = Muy alto
agents-effort-xhigh-detail = Mucho más lento y caro, para trabajos largos
agents-effort-max = Máximo
agents-effort-max-detail = El más lento y caro, cuando nada más basta
agents-trash = Eliminadas recientemente
agents-trash-detail = Las sesiones eliminadas se pueden recuperar durante { $days } días. Después desaparecen para siempre.
agents-trash-when = { $project } · eliminada: { $time }
agents-bring-back = Recuperar
agents-brought-back = «{ $session }» recuperada
agents-spent = Contexto y coste
agents-context-full = Contexto al { $percent } %
agents-dollars = { $amount } $
agents-dollars-under = menos de { $amount } $
agents-tokens = { $count } tokens
agents-tokens-of = { $count } de { $most } tokens
agents-context = Contexto
agents-context-detail = Lo que el modelo lee con cada mensaje. Cuando está casi lleno, se resume el principio de la sesión.
agents-cost = Coste hasta ahora
agents-cost-detail = Con los agentes que inició esta sesión
agents-cost-unknown = Desconocido
agents-cost-unknown-detail = lys no conoce el precio de todos los modelos de esta sesión. Puede indicarlo en el proveedor, en Ajustes.
agents-cost-flat = Sin cargo por token
agents-cost-over = más de { $cost }
agents-read-new = Leído
agents-read-again = Leído de nuevo
agents-read-again-detail = El modelo aún lo recordaba, lo que cuesta menos
agents-wrote = Escrito
agents-fold = Resumir ahora
agents-fold-failed = No se pudo resumir la sesión
agents-review = Revisar…
agents-review-project = Lo que trae el proyecto…
agents-review-failed = No se pudo leer lo que trae el proyecto
agents-brings = Este proyecto trae { $what }. Nada de ello se usa hasta que usted confíe en el proyecto.
agents-brings-changed = Esto ha cambiado desde que usted confió en el proyecto: { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } hook
   *[other] { $count } hooks
}
agents-brings-servers = { $count ->
    [one] { $count } servidor MCP
   *[other] { $count } servidores MCP
}
agents-brings-commands = { $count ->
    [one] { $count } comando
   *[other] { $count } comandos
}
agents-brings-skills = { $count ->
    [one] { $count } habilidad
   *[other] { $count } habilidades
}
agents-brings-agents = { $count ->
    [one] { $count } tipo de agente
   *[other] { $count } tipos de agente
}
agents-brings-hook = Hook { $name }
agents-brings-server = Servidor MCP { $name }
agents-brings-command = Comando { $name }
agents-brings-skill = Habilidad { $name }
agents-brings-agent = Agente { $name }
agents-brings-nothing = Este proyecto no trae hooks, servidores MCP ni comandos.
agents-brings-problem = Esto no se puede usar: { $why }
agents-brings-long = Es demasiado largo para mostrarlo aquí. Abra el archivo para leerlo.
agents-trust-ask = ¿Confiar en { $project }?
agents-trusted = Usted confía en { $project }
agents-trust-means = Si confía en él, sus hooks y servidores MCP se ejecutan con sus permisos y sin preguntar. Lo demás es lo que se dice a los agentes. Si algo cambia, se le pregunta de nuevo. Una sesión ya empezada no recibe servidores MCP nuevos.
agents-trust = Confiar en este proyecto
agents-trust-end = Dejar de confiar
agents-trust-not = No confiar
agents-trusts = Confía en { $project }
agents-trusts-not = Ya no confía en { $project }
agents-trust-stale = El proyecto ha cambiado desde que lo revisó
agents-go-back = Volver atrás…
agents-go-back-here = Volver a antes de esto…
agents-only-files = Solo archivos
agents-back-choose = ¿Volver a antes de qué mensaje?
agents-back-earlier = Para mensajes más antiguos, pulse primero «Mostrar lo anterior» sobre la conversación.
agents-back-failed = La sesión no pudo volver atrás
agents-back-busy = La sesión u otra de este proyecto está trabajando
agents-back-both = La conversación y los archivos
agents-back-conversation = Solo la conversación
agents-back-files = Solo los archivos
agents-back-ask = ¿Volver a antes de «{ $text }»?
agents-back-drops = Lo que se dijo desde ahí desaparece, y su mensaje vuelve al campo.
agents-back-undo = Puede deshacerlo.
agents-back-undone = Deshacer la vuelta atrás
agents-back-do = Volver atrás
agents-went-back = Se volvió a antes de «{ $text }»
agents-back-created = { $path } vuelve
agents-back-changed = { $path } vuelve a como estaba
agents-back-deleted = { $path } se elimina
agents-back-by-other = { $change }, no por esta sesión
agents-back-not-kept = Los archivos no se guardaron en ese momento, así que solo vuelve atrás la conversación.
agents-back-same = Los archivos del proyecto están como entonces.
agents-back-count = { $count ->
    [one] Cambia { $count } archivo del proyecto:
   *[other] Cambian { $count } archivos del proyecto:
}
agents-back-others = { $count ->
    [one] { $count } de ellos lo escribió por última vez usted u otro programa, no esta sesión.
   *[other] { $count } de ellos los escribió por última vez usted u otro programa, no esta sesión.
}
agents-back-more = y { $count } más
agents-back-stays = Esto no se puede deshacer: lo que hicieron los comandos, los archivos fuera del proyecto y los que git ignora.
agents-back-left = { $count ->
    [one] { $count } archivo se escribió mientras tanto y queda como está: { $files }
   *[other] { $count } archivos se escribieron mientras tanto y quedan como están: { $files }
}
agents-editor = Escribir en su editor
agents-editor-none = Defina $VISUAL o $EDITOR para escribir en un editor
agents-editor-failed = No se pudo tomar el texto de su editor
agents-find = Buscar en la conversación
agents-find-nth = { $nth } de { $count }
agents-find-before = Anterior
agents-find-after = Posterior
agents-more-actions = Más acciones
agents-add = Añadir archivos, comandos y más
agents-add-mention = Mencionar un archivo del proyecto
agents-add-command = Ejecutar un comando
agents-changes = Cambios
agents-approvals = Cuándo pregunta
agents-approvals-rules = Preguntar antes
agents-approvals-rules-detail = Pregunta antes de ejecutar comandos y antes de los cambios que indiquen sus reglas
agents-approvals-all = No preguntar nunca
agents-approvals-all-detail = Ejecuta y cambia todo sin preguntar, salvo lo que sus reglas prohíben
agents-tokens-thousands = { $count } mil tokens
agents-did-run =
    { $count ->
        [one] un comando ejecutado
       *[other] { $count } comandos ejecutados
    }
agents-did-read =
    { $count ->
        [one] un archivo leído
       *[other] { $count } archivos leídos
    }
agents-did-search =
    { $count ->
        [one] una búsqueda
       *[other] { $count } búsquedas
    }
agents-did-edit =
    { $count ->
        [one] un archivo editado
       *[other] { $count } archivos editados
    }
agents-did-fetch =
    { $count ->
        [one] una página abierta
       *[other] { $count } páginas abiertas
    }
agents-did-other =
    { $count ->
        [one] un paso
       *[other] { $count } pasos
    }
agents-field-new = Pida un cambio en { $project } o pregunte algo
agents-field-goes-on = Responder…
agents-new-ask = ¿Qué hacemos en { $project }?
agents-new-project = Proyecto: { $project }
agents-recent = Recientes
agents-folded = { $count ->
    [one] { $count } sesión
   *[other] { $count } sesiones
}
agents-fold-project = Plegar o desplegar el proyecto
agents-copy = Copiar
agents-copy-message = Copiar el mensaje
agents-open-picture = Abrir la imagen
agents-open-picture-failed = No se pudo abrir la imagen
agents-always-what = ¿Qué permite «{ $button }»?
agents-approvals-edits = Editar libremente
agents-approvals-edits-detail = Nunca pregunta antes de cambiar archivos del proyecto; antes de los comandos sí
agents-never-ask = ¿No preguntar nunca en esta sesión?
agents-never-ask-means = Los agentes en { $project } podrán ejecutar cualquier comando y cambiar cualquier archivo que usted pueda cambiar, sin preguntar.
agents-never-ask-ends = Lo que sus reglas prohíben sigue prohibido. Solo vale para esta sesión.
agents-place = Dónde trabaja
agents-place-project = En { $project }
agents-place-project-detail = Cambia sus archivos directamente
agents-place-copy = En una copia
agents-place-copy-detail = Sus archivos quedan como están hasta que traiga los cambios
agents-place-from = Con qué empieza la copia
agents-place-now = Como está ahora
agents-place-now-on = { $branch }, como está ahora
agents-place-now-detail = Con lo que aún no ha confirmado
agents-copy-on = Trabaja en una copia, en { $branch }
agents-copy-bring = Traer los cambios
agents-copy-open = Abrir la carpeta
agents-copy-drop = Desechar la copia…
agents-copy-keep = Conservarla
agents-copy-brought = { $count ->
    [one] { $count } archivo traído a { $project }
   *[other] { $count } archivos traídos a { $project }
}
agents-copy-nothing = { $project } ya lo tiene todo
agents-copy-clashes = No se trajo nada
agents-copy-clashes-means = Estos archivos cambiaron en la copia y en { $project }, en los mismos lugares. Pida que se combinen en la copia o cámbielos usted:
agents-copy-bring-failed = No se pudieron traer los cambios
agents-copy-busy = La sesión está trabajando
agents-copy-look-failed = No se pudo leer la copia
agents-copy-stale = La copia ha cambiado desde que la revisó
agents-copy-drop-failed = No se pudo desechar la copia
agents-copy-dropped = La copia ya no está, y la sesión sigue en { $project }
agents-copy-drop-ask = ¿Desechar la copia?
agents-copy-files = { $count ->
    [one] { $count } archivo cambiado está solo en la copia:
   *[other] { $count } archivos cambiados están solo en la copia:
}
agents-copy-commits = { $count ->
    [one] { $count } commit está solo en la copia:
   *[other] { $count } commits están solo en la copia:
}
agents-copy-ignored = También se pierden los archivos que git ignora:
agents-copy-drop-means = Esto no se puede deshacer. La conversación se conserva.
agents-copy-drop-do = Desechar
agents-clear = Borrar
agents-choose = Elegir
agents-copied = Copiado
agents-scroll = Desplazarse
agents-models-failed = No se pudieron cargar los modelos
agents-question-of = Pregunta { $nth } de { $count }
agents-goal = Objetivo…
agents-goal-clear = Quitar el objetivo
agents-goal-ask = ¿Qué debe conseguir esta sesión?
agents-goal-means = El agente trabaja hasta conseguirlo. Cada vez que termina, un modelo comprueba el objetivo, hasta { $count } veces después de su último mensaje, y dice qué falta.
agents-goal-set = Fijar el objetivo
agents-goal-not-set = No se pudo fijar el objetivo
agents-goal-not-cleared = No se pudo quitar el objetivo
agents-goal-line = Objetivo: { $goal }
agents-goal-open = Aún no conseguido
agents-goal-met = Conseguido
agents-goal-asks = Detenido: le necesita
agents-goal-cancelled = Detenido por usted
agents-goal-failed = Detenido por un error
agents-goal-spent = Detenido: sigue sin conseguirse
agents-goal-unjudged = Detenido: no se pudo comprobar el objetivo
agents-goal-resumes = Con su próximo mensaje continúa.
agents-goal-rounds = { $count ->
    [one] comprobado una vez
   *[other] comprobado { $count } veces
}
agents-judging = Comprobando el objetivo
