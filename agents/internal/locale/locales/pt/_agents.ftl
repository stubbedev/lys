agents-read = Ler { $path }
agents-write = Escrever { $path }
agents-edit = Editar { $path }
agents-list = Listar os ficheiros em { $path }
agents-search = Procurar { $pattern } em { $path }
agents-run = Executar { $command }
agents-run-in =
    Executar { $command }
    em { $dir }
agents-ask = Perguntar: { $questions }
agents-steps = Atualizar os passos
agents-jobs-list = Listar as tarefas em segundo plano
agents-jobs-wait = Aguardar as tarefas em segundo plano
agents-jobs-read-one = Ler a saída de { $job }
agents-jobs-wait-one = Aguardar { $job }
agents-jobs-stop-one = Parar { $job }
agents-type =
    Escrever { $text }
    em { $command }
agents-fetch = Obter { $url }
agents-fetch-local =
    Obter { $url }
    do seu próprio computador ou rede
agents-lsp = Perguntar a { $server } sobre { $path }
agents-lsp-start =
    Iniciar o servidor de linguagem { $server } em { $dir }
    para { $path }. Pode executar código do projeto.
agents-lsp-rename =
    Mudar o nome de { $symbol } para { $name } em
    { $paths }
agents-mcp-start =
    Iniciar o servidor MCP { $server } do projeto:
    { $command }
agents-mcp-servers = Listar os servidores MCP
agents-mcp-tools = Listar as ferramentas de { $server }
agents-mcp-call =
    Chamar { $tool } de { $server } com
    { $arguments }
agents-mcp-resources = Listar os recursos de { $server }
agents-mcp-read = Ler { $uri } de { $server }
agents-mcp-form = { $server } pergunta: { $question }
agents-mcp-form-agree = { $server } pergunta se concorda
agents-mcp-form-none = Sem resposta
agents-mcp-form-wrong = “{ $answer }” não serve
agents-mcp-form-integer = Um número inteiro
agents-mcp-form-number = Um número
agents-mcp-form-email = Um endereço de e-mail
agents-mcp-form-uri = Um endereço com seu esquema, como https://
agents-mcp-form-date = Um dia, como 2026-01-31
agents-mcp-form-date-time = Dia e hora, como 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Um destes: { $choices }
agents-mcp-form-least = No mínimo { $least }
agents-mcp-form-most = No máximo { $most }
agents-mcp-form-length-least = No mínimo { $least } caracteres
agents-mcp-form-length-most = No máximo { $most } caracteres
agents-mcp-form-choices-least = Escolha no mínimo { $least }
agents-mcp-form-choices-most = Escolha no máximo { $most }
agents-mcp-form-default = { $default } se ficar vazio
agents-mcp-form-optional = Pode ficar vazio
agents-mcp-sign-in = Iniciar sessão em { $server } com { $host }?
agents-mcp-sign-in-how = Abra a página, inicie sessão lá e volte. A sua palavra-passe vai apenas para essa página.
agents-page-done = A sessão foi iniciada. Pode fechar este separador.
agents-page-refused = O início de sessão foi recusado. Feche este separador e tente de novo.
agents-page-stale = Este não é o início de sessão esperado. Feche este separador e recomece.
agents-memory-read = Ler a nota { $id }
agents-memory-search = Procurar { $query } nas notas
agents-memory-list = Listar as notas
agents-memory-delete = Eliminar a nota { $id }
agents-memory-save =
    Guardar uma nota para sessões posteriores neste projeto:
    { $title }
    { $content }
agents-memory-save-global =
    Guardar uma nota para sessões posteriores em todos os projetos:
    { $title }
    { $content }
agents-skill = Abrir a skill { $skill }
agents-skill-file = Ler { $file } da skill { $skill }
agents-skill-script = Executa ficheiros da skill { $skill } do projeto, que são novos ou foram alterados.
agents-hooks =
    Executar os hooks do projeto em cada um destes momentos:
    { $commands }
agents-agent = Pôr a trabalhar um agente do tipo { $kind }: { $title }
agents-agent-worktree = Trabalha num worktree git próprio, num novo ramo, em .worktrees do repositório.
agents-agent-list = Listar os agentes iniciados
agents-agent-wait = Aguardar o agente { $agent }
agents-agent-tell = Dizer algo ao agente { $agent }
agents-agent-cancel = Cancelar o agente { $agent }
agents-covers-project = Em todas as sessões do projeto { $path }, até o retirar.
agents-covers-worktree = Apenas para o agente «{ $agent }» no seu worktree { $path } e para os que ele iniciar.
agents-covers-copy = Apenas para esta sessão, na sua cópia { $path }.
agents-covers-peer = Apenas para o que a sessão «{ $title }» a mandar fazer.
agents-always-in = { $what }, em { $folders } e nas pastas que contém
agents-always-rule = Tudo o que cabe na regra { $rule }
agents-always-write = Criar e alterar ficheiros
agents-always-exactly = Executar exatamente isto em { $dir }: { $command }
agents-always-type = Escrever qualquer coisa nisto, executado em { $dir }: { $command }
agents-always-command = Executar { $command }, com quaisquer argumentos
agents-always-files = Executar { $command } em ficheiros
agents-always-fetch = Obter qualquer página de { $host }
agents-always-search = Pesquisar qualquer coisa na web com { $provider } ({ $host })
agents-always-mcp-call = Chamar { $tool } de { $server } com quaisquer argumentos
agents-always-mcp-read = Ler qualquer coisa de { $server }
agents-always-notes = Guardar, alterar e eliminar notas, deste projeto e para todos os projetos
agents-always-peer = Dizer qualquer coisa à sessão «{ $title }»
agents-always-worktree = Criar worktrees do git para agentes
agents-peers-list = Listar as outras sessões do projeto
agents-peers-tell =
    Dizer à sessão «{ $title }»:
    { $text }
agents-search-web = Procurar «{ $query }» na web com { $provider } ({ $host })
