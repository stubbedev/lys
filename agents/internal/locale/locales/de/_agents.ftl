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
agents-type =
    { $text } eingeben
    in { $command }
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
agents-mcp-form = { $server } fragt: { $question }
agents-mcp-form-agree = { $server } fragt, ob Sie zustimmen
agents-mcp-form-none = Keine Antwort
agents-mcp-form-wrong = „{ $answer }“ passt nicht
agents-mcp-form-integer = Eine ganze Zahl
agents-mcp-form-number = Eine Zahl
agents-mcp-form-email = Eine E-Mail-Adresse
agents-mcp-form-uri = Eine Adresse mit Schema, wie https://
agents-mcp-form-date = Ein Tag, wie 2026-01-31
agents-mcp-form-date-time = Tag und Uhrzeit, wie 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Eines von: { $choices }
agents-mcp-form-least = Mindestens { $least }
agents-mcp-form-most = Höchstens { $most }
agents-mcp-form-length-least = Mindestens { $least } Zeichen
agents-mcp-form-length-most = Höchstens { $most } Zeichen
agents-mcp-form-choices-least = Mindestens { $least } auswählen
agents-mcp-form-choices-most = Höchstens { $most } auswählen
agents-mcp-form-default = { $default }, wenn leer
agents-mcp-form-optional = Darf leer bleiben
agents-mcp-sign-in = Bei { $server } über { $host } anmelden?
agents-mcp-sign-in-how = Öffnen Sie die Seite, melden Sie sich dort an und kommen Sie zurück. Ihr Passwort geht nur an diese Seite.
agents-page-done = Die Anmeldung ist abgeschlossen. Sie können diesen Tab schließen.
agents-page-refused = Die Anmeldung wurde abgelehnt. Schließen Sie diesen Tab und versuchen Sie es erneut.
agents-page-stale = Auf diese Anmeldung wird nicht gewartet. Schließen Sie diesen Tab und beginnen Sie von vorn.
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
agents-covers-project = In jeder Sitzung des Projekts { $path }, bis Sie es zurücknehmen.
agents-covers-worktree = Nur für den Agenten „{ $agent }“ in seinem Worktree { $path } und für die, die er startet.
agents-covers-copy = Nur für diese Sitzung, in ihrer Kopie { $path }.
agents-covers-peer = Nur für das, was die Sitzung „{ $title }“ sie tun lässt.
agents-always-in = { $what }, in { $folders } und den Ordnern darin
agents-always-rule = Alles, was unter die Regel { $rule } fällt
agents-always-write = Dateien anlegen und ändern
agents-always-exactly = Genau dies in { $dir } ausführen: { $command }
agents-always-type = Beliebiges in dies eingeben, ausgeführt in { $dir }: { $command }
agents-always-command = { $command } ausführen, mit beliebigen Argumenten
agents-always-files = { $command } auf Dateien anwenden
agents-always-fetch = Jede Seite von { $host } abrufen
agents-always-search = Im Web nach allem suchen, mit { $provider } ({ $host })
agents-always-mcp-call = { $tool } von { $server } aufrufen, mit beliebigen Argumenten
agents-always-mcp-read = Alles von { $server } lesen
agents-always-notes = Notizen behalten, ändern und löschen, dieses Projekts und für jedes Projekt
agents-always-peer = Der Sitzung „{ $title }“ alles mitteilen
agents-always-worktree = Git-Worktrees für Agenten anlegen
agents-peers-list = Die anderen Sitzungen des Projekts auflisten
agents-peers-tell =
    Der Sitzung „{ $title }“ sagen:
    { $text }
agents-search-web = Im Web nach „{ $query }“ suchen, mit { $provider } ({ $host })
