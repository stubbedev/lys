agents-read = Leer { $path }
agents-write = Escribir { $path }
agents-edit = Editar { $path }
agents-list = Listar los archivos de { $path }
agents-search = Buscar { $pattern } en { $path }
agents-run = Ejecutar { $command }
agents-run-in =
    Ejecutar { $command }
    en { $dir }
agents-ask = Preguntar: { $questions }
agents-steps = Actualizar los pasos
agents-jobs-list = Listar las tareas en segundo plano
agents-jobs-wait = Esperar a las tareas en segundo plano
agents-jobs-read-one = Leer la salida de { $job }
agents-jobs-wait-one = Esperar a { $job }
agents-jobs-stop-one = Detener { $job }
agents-type =
    Escribir { $text }
    en { $command }
agents-fetch = Obtener { $url }
agents-fetch-local =
    Obtener { $url }
    de su propio equipo o red
agents-lsp = Preguntar a { $server } por { $path }
agents-lsp-start =
    Iniciar el servidor de lenguaje { $server } en { $dir }
    para { $path }. Puede ejecutar código del proyecto.
agents-lsp-rename =
    Cambiar el nombre de { $symbol } a { $name } en
    { $paths }
agents-mcp-start =
    Iniciar el servidor MCP { $server } del proyecto:
    { $command }
agents-mcp-servers = Listar los servidores MCP
agents-mcp-tools = Listar las herramientas de { $server }
agents-mcp-call =
    Llamar a { $tool } de { $server } con
    { $arguments }
agents-mcp-resources = Listar los recursos de { $server }
agents-mcp-read = Leer { $uri } de { $server }
agents-mcp-form = { $server } pregunta: { $question }
agents-mcp-form-agree = { $server } pregunta si está de acuerdo
agents-mcp-form-none = Sin respuesta
agents-mcp-form-wrong = «{ $answer }» no es válido
agents-mcp-form-integer = Un número entero
agents-mcp-form-number = Un número
agents-mcp-form-email = Una dirección de correo
agents-mcp-form-uri = Una dirección con su esquema, como https://
agents-mcp-form-date = Un día, como 2026-01-31
agents-mcp-form-date-time = Día y hora, como 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Uno de: { $choices }
agents-mcp-form-least = Al menos { $least }
agents-mcp-form-most = Como máximo { $most }
agents-mcp-form-length-least = Al menos { $least } caracteres
agents-mcp-form-length-most = Como máximo { $most } caracteres
agents-mcp-form-choices-least = Elija al menos { $least }
agents-mcp-form-choices-most = Elija como máximo { $most }
agents-mcp-form-default = { $default } si se deja vacío
agents-mcp-form-optional = Se puede dejar vacío
agents-mcp-sign-in = ¿Iniciar sesión en { $server } con { $host }?
agents-mcp-sign-in-how = Abra la página, inicie sesión allí y vuelva. Su contraseña solo va a esa página.
agents-page-done = La sesión está iniciada. Puede cerrar esta pestaña.
agents-page-refused = Se rechazó el inicio de sesión. Cierre esta pestaña e inténtelo de nuevo.
agents-page-stale = No se espera este inicio de sesión. Cierre esta pestaña y empiece de nuevo.
agents-memory-read = Leer la nota { $id }
agents-memory-search = Buscar { $query } en las notas
agents-memory-list = Listar las notas
agents-memory-delete = Eliminar la nota { $id }
agents-memory-save =
    Guardar una nota para sesiones posteriores en este proyecto:
    { $title }
    { $content }
agents-memory-save-global =
    Guardar una nota para sesiones posteriores en todos los proyectos:
    { $title }
    { $content }
agents-skill = Abrir la skill { $skill }
agents-skill-file = Leer { $file } de la skill { $skill }
agents-skill-script = Ejecuta archivos de la skill { $skill } del proyecto, que son nuevos o han cambiado.
agents-hooks =
    Ejecutar los hooks del proyecto en cada uno de estos momentos:
    { $commands }
agents-agent = Poner a trabajar a un agente del tipo { $kind }: { $title }
agents-agent-worktree = Trabaja en un worktree de git propio, en una rama nueva, en .worktrees del repositorio.
agents-agent-list = Mostrar los agentes que inició
agents-agent-wait = Esperar al agente { $agent }
agents-agent-tell = Decir algo al agente { $agent }
agents-agent-cancel = Cancelar el agente { $agent }
agents-covers-project = En todas las sesiones del proyecto { $path }, hasta que lo retire.
agents-covers-worktree = Solo para el agente «{ $agent }» en su worktree { $path } y para los que inicie.
agents-covers-copy = Solo para esta sesión, en su copia { $path }.
agents-covers-peer = Solo para lo que la sesión «{ $title }» le haga hacer.
agents-always-in = { $what }, en { $folders } y las carpetas que contiene
agents-always-rule = Todo lo que entra en la regla { $rule }
agents-always-write = Crear y cambiar archivos
agents-always-exactly = Ejecutar exactamente esto en { $dir }: { $command }
agents-always-type = Escribir cualquier cosa en esto, ejecutado en { $dir }: { $command }
agents-always-command = Ejecutar { $command }, con cualquier argumento
agents-always-files = Ejecutar { $command } sobre archivos
agents-always-fetch = Obtener cualquier página de { $host }
agents-always-search = Buscar cualquier cosa en la web con { $provider } ({ $host })
agents-always-mcp-call = Llamar a { $tool } de { $server } con cualquier argumento
agents-always-mcp-read = Leer cualquier cosa de { $server }
agents-always-notes = Guardar, cambiar y eliminar notas, de este proyecto y para todos los proyectos
agents-always-peer = Decir cualquier cosa a la sesión «{ $title }»
agents-always-worktree = Crear worktrees de git para agentes
agents-peers-list = Listar las otras sesiones del proyecto
agents-peers-tell =
    Decir a la sesión «{ $title }»:
    { $text }
agents-search-web = Buscar «{ $query }» en la web con { $provider } ({ $host })
