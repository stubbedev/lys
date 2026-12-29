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
agents-covers-session = Si se permite para la sesión, vale para la sesión y sus agentes.
agents-covers-worktree = Si se permite para la sesión, vale solo para el agente «{ $agent }» en su worktree { $path } y para los que inicie.
agents-covers-peer = Si se permite para la sesión, vale solo para lo que la sesión «{ $title }» le haga hacer.
agents-peers-list = Listar las otras sesiones del proyecto
agents-peers-tell =
    Decir a la sesión «{ $title }»:
    { $text }
agents-search-web = Buscar «{ $query }» en la web con { $provider } ({ $host })
