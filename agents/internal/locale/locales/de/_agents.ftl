agents-read = { $path } lesen
agents-write = { $path } schreiben
agents-edit = { $path } bearbeiten
agents-list = Dateien in { $path } auflisten
agents-search = In { $path } nach { $pattern } suchen
agents-run = { $command } ausführen
agents-run-in =
    { $command } ausführen
    in { $dir }
agents-ask = Fragen: { $questions }
agents-steps = Schritte aktualisieren
agents-jobs-list = Hintergrundaufgaben auflisten
agents-jobs-wait = Auf die Hintergrundaufgaben warten
agents-jobs-read-one = Ausgabe von { $job } lesen
agents-jobs-wait-one = Auf { $job } warten
agents-jobs-stop-one = { $job } beenden
agents-fetch = { $url } abrufen
agents-fetch-local =
    { $url }
    vom eigenen Rechner oder Netzwerk abrufen
agents-lsp = { $server } zu { $path } befragen
agents-lsp-start =
    Den Sprachserver { $server } in { $dir } starten,
    für { $path }. Er kann Code des Projekts ausführen.
agents-lsp-rename =
    { $symbol } in { $name } umbenennen, in
    { $paths }
agents-mcp-start =
    Den MCP-Server { $server } des Projekts starten:
    { $command }
agents-mcp-servers = Die MCP-Server auflisten
agents-mcp-tools = Die Werkzeuge von { $server } auflisten
agents-mcp-call =
    { $tool } von { $server } aufrufen mit
    { $arguments }
agents-mcp-resources = Die Ressourcen von { $server } auflisten
agents-mcp-read = { $uri } von { $server } lesen
agents-memory-read = Die Notiz { $id } lesen
agents-memory-search = Die Notizen nach { $query } durchsuchen
agents-memory-list = Die Notizen auflisten
agents-memory-delete = Die Notiz { $id } löschen
agents-memory-save =
    Eine Notiz für spätere Sitzungen in diesem Projekt behalten:
    { $title }
    { $content }
agents-memory-save-global =
    Eine Notiz für spätere Sitzungen in jedem Projekt behalten:
    { $title }
    { $content }
agents-skill = Den Skill { $skill } öffnen
agents-skill-file = { $file } des Skills { $skill } lesen
agents-skill-script = Er führt Dateien des Skills { $skill } des Projekts aus, die neu oder geändert sind.
agents-hooks =
    Die Hooks des Projekts in jedem solchen Moment ausführen:
    { $commands }
agents-agent = Einen Agenten der Art { $kind } arbeiten lassen: { $title }
agents-agent-worktree = Er arbeitet in einem eigenen Git-Worktree auf einem neuen Branch, in .worktrees des Repositorys.
agents-agent-list = Die gestarteten Agenten auflisten
agents-agent-wait = Auf den Agenten { $agent } warten
agents-agent-tell = Dem Agenten { $agent } etwas mitteilen
agents-agent-cancel = Den Agenten { $agent } abbrechen
agents-covers-session = Für die Sitzung erlaubt, gilt es für die Sitzung und ihre Agenten.
agents-covers-worktree = Für die Sitzung erlaubt, gilt es nur für den Agenten „{ $agent }“ in seinem Worktree { $path } und für die, die er startet.
agents-covers-peer = Für die Sitzung erlaubt, gilt es nur für das, was die Sitzung „{ $title }“ sie tun lässt.
agents-peers-list = Die anderen Sitzungen des Projekts auflisten
agents-peers-tell =
    Der Sitzung „{ $title }“ sagen:
    { $text }
agents-search-web = Im Web nach „{ $query }“ suchen, mit { $provider } ({ $host })
