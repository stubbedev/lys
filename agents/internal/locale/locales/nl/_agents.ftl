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
agents-type =
    { $text } typen
    in { $command }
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
agents-mcp-form = { $server } vraagt: { $question }
agents-mcp-form-agree = { $server } vraagt of u akkoord gaat
agents-mcp-form-none = Geen antwoord
agents-mcp-form-wrong = ‘{ $answer }’ past niet
agents-mcp-form-integer = Een geheel getal
agents-mcp-form-number = Een getal
agents-mcp-form-email = Een e-mailadres
agents-mcp-form-uri = Een adres met schema, zoals https://
agents-mcp-form-date = Een dag, zoals 2026-01-31
agents-mcp-form-date-time = Dag en tijd, zoals 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Een van: { $choices }
agents-mcp-form-least = Minstens { $least }
agents-mcp-form-most = Hoogstens { $most }
agents-mcp-form-length-least = Minstens { $least } tekens
agents-mcp-form-length-most = Hoogstens { $most } tekens
agents-mcp-form-choices-least = Kies er minstens { $least }
agents-mcp-form-choices-most = Kies er hoogstens { $most }
agents-mcp-form-default = { $default } als het leeg blijft
agents-mcp-form-optional = Mag leeg blijven
agents-mcp-sign-in = Aanmelden bij { $server } via { $host }?
agents-mcp-sign-in-how = Open de pagina, meld u daar aan en kom terug. Uw wachtwoord gaat alleen naar die pagina.
agents-page-done = De aanmelding is voltooid. U kunt dit tabblad sluiten.
agents-page-refused = De aanmelding is geweigerd. Sluit dit tabblad en probeer het opnieuw.
agents-page-stale = Op deze aanmelding wordt niet gewacht. Sluit dit tabblad en begin opnieuw.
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
agents-covers-project = In elke sessie van het project { $path }, totdat u het intrekt.
agents-covers-worktree = Alleen voor de agent ‘{ $agent }’ in zijn worktree { $path } en voor de agents die hij start.
agents-covers-copy = Alleen voor deze sessie, in haar kopie { $path }.
agents-covers-peer = Alleen voor wat de sessie ‘{ $title }’ haar laat doen.
agents-always-in = { $what }, in { $folders } en de mappen daarin
agents-always-rule = Alles wat onder de regel { $rule } valt
agents-always-write = Bestanden maken en wijzigen
agents-always-exactly = Precies dit uitvoeren in { $dir }: { $command }
agents-always-type = Alles typen in dit, uitgevoerd in { $dir }: { $command }
agents-always-command = { $command } uitvoeren, met welke argumenten ook
agents-always-files = { $command } uitvoeren op bestanden
agents-always-fetch = Elke pagina van { $host } ophalen
agents-always-search = Naar alles zoeken op het web met { $provider } ({ $host })
agents-always-mcp-call = { $tool } van { $server } aanroepen, met welke argumenten ook
agents-always-mcp-read = Alles lezen van { $server }
agents-always-notes = Notities bewaren, wijzigen en verwijderen, van dit project en voor elk project
agents-always-peer = De sessie ‘{ $title }’ van alles vertellen
agents-always-worktree = Git-worktrees maken voor agents
agents-peers-list = De andere sessies van het project tonen
agents-peers-tell =
    Tegen de sessie ‘{ $title }’ zeggen:
    { $text }
agents-search-web = Op het web naar ‘{ $query }’ zoeken met { $provider } ({ $host })
