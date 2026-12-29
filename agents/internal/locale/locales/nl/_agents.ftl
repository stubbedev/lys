agents-read = { $path } lezen
agents-write = { $path } schrijven
agents-edit = { $path } bewerken
agents-list = Bestanden in { $path } weergeven
agents-search = Zoeken naar { $pattern } in { $path }
agents-run = { $command } uitvoeren
agents-run-in =
    { $command } uitvoeren
    in { $dir }
agents-ask = Vragen: { $questions }
agents-steps = Stappen bijwerken
agents-jobs-list = Achtergrondtaken weergeven
agents-jobs-wait = Wachten op de achtergrondtaken
agents-jobs-read-one = Uitvoer van { $job } lezen
agents-jobs-wait-one = Wachten op { $job }
agents-jobs-stop-one = { $job } stoppen
agents-fetch = { $url } ophalen
agents-fetch-local =
    { $url }
    van de eigen computer of het eigen netwerk ophalen
agents-lsp = { $server } vragen over { $path }
agents-lsp-start =
    De taalserver { $server } starten in { $dir }
    voor { $path }. Deze kan code van het project uitvoeren.
agents-lsp-rename =
    { $symbol } hernoemen naar { $name } in
    { $paths }
agents-mcp-start =
    De MCP-server { $server } van het project starten:
    { $command }
agents-mcp-servers = De MCP-servers tonen
agents-mcp-tools = De hulpmiddelen van { $server } tonen
agents-mcp-call =
    { $tool } van { $server } aanroepen met
    { $arguments }
agents-mcp-resources = De bronnen van { $server } tonen
agents-mcp-read = { $uri } van { $server } lezen
agents-memory-read = De notitie { $id } lezen
agents-memory-search = In de notities zoeken naar { $query }
agents-memory-list = De notities tonen
agents-memory-delete = De notitie { $id } verwijderen
agents-memory-save =
    Een notitie bewaren voor latere sessies in dit project:
    { $title }
    { $content }
agents-memory-save-global =
    Een notitie bewaren voor latere sessies in elk project:
    { $title }
    { $content }
agents-skill = De skill { $skill } openen
agents-skill-file = { $file } van de skill { $skill } lezen
agents-skill-script = Dit voert bestanden van de skill { $skill } van het project uit, die nieuw of gewijzigd zijn.
agents-hooks =
    De hooks van het project op elk van deze momenten uitvoeren:
    { $commands }
agents-agent = Een agent van de soort { $kind } laten werken: { $title }
agents-agent-worktree = Deze werkt in een eigen git-worktree, op een nieuwe branch, in .worktrees van de repository.
agents-agent-list = De gestarte agents tonen
agents-agent-wait = Op de agent { $agent } wachten
agents-agent-tell = De agent { $agent } iets vertellen
agents-agent-cancel = De agent { $agent } annuleren
agents-covers-session = Toegestaan voor de sessie geldt het voor de sessie en haar agents.
agents-covers-worktree = Toegestaan voor de sessie geldt het alleen voor de agent ‘{ $agent }’ in zijn worktree { $path } en voor de agents die hij start.
agents-covers-peer = Toegestaan voor de sessie geldt het alleen voor wat de sessie ‘{ $title }’ haar laat doen.
agents-peers-list = De andere sessies van het project tonen
agents-peers-tell =
    Tegen de sessie ‘{ $title }’ zeggen:
    { $text }
agents-search-web = Op het web naar ‘{ $query }’ zoeken met { $provider } ({ $host })
