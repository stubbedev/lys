agents-read = Leggi { $path }
agents-write = Scrivi { $path }
agents-edit = Modifica { $path }
agents-list = Elenca i file in { $path }
agents-search = Cerca { $pattern } in { $path }
agents-run = Esegui { $command }
agents-run-in =
    Esegui { $command }
    in { $dir }
agents-ask = Chiedi: { $questions }
agents-steps = Aggiorna i passaggi
agents-jobs-list = Elenca le attività in background
agents-jobs-wait = Attendi le attività in background
agents-jobs-read-one = Leggi l’output di { $job }
agents-jobs-wait-one = Attendi { $job }
agents-jobs-stop-one = Interrompi { $job }
agents-type =
    Digitare { $text }
    in { $command }
agents-fetch = Scarica { $url }
agents-fetch-local =
    Scarica { $url }
    dal proprio computer o dalla propria rete
agents-lsp = Chiedi a { $server } di { $path }
agents-lsp-start =
    Avvia il server di linguaggio { $server } in { $dir }
    per { $path }. Può eseguire codice del progetto.
agents-lsp-rename =
    Rinomina { $symbol } in { $name } nei file
    { $paths }
agents-mcp-start =
    Avvia il server MCP { $server } del progetto:
    { $command }
agents-mcp-servers = Elenca i server MCP
agents-mcp-tools = Elenca gli strumenti di { $server }
agents-mcp-call =
    Chiama { $tool } di { $server } con
    { $arguments }
agents-mcp-resources = Elenca le risorse di { $server }
agents-mcp-read = Leggi { $uri } da { $server }
agents-mcp-form = { $server } chiede: { $question }
agents-mcp-form-agree = { $server } chiede se sei d’accordo
agents-mcp-form-none = Nessuna risposta
agents-mcp-form-wrong = «{ $answer }» non va bene
agents-mcp-form-integer = Un numero intero
agents-mcp-form-number = Un numero
agents-mcp-form-email = Un indirizzo email
agents-mcp-form-uri = Un indirizzo con il suo schema, come https://
agents-mcp-form-date = Un giorno, come 2026-01-31
agents-mcp-form-date-time = Giorno e ora, come 2026-01-31T12:00:00Z
agents-mcp-form-one-of = Uno tra: { $choices }
agents-mcp-form-least = Almeno { $least }
agents-mcp-form-most = Al massimo { $most }
agents-mcp-form-length-least = Almeno { $least } caratteri
agents-mcp-form-length-most = Al massimo { $most } caratteri
agents-mcp-form-choices-least = Scegline almeno { $least }
agents-mcp-form-choices-most = Scegline al massimo { $most }
agents-mcp-form-default = { $default } se lasciato vuoto
agents-mcp-form-optional = Può restare vuoto
agents-mcp-sign-in = Accedere a { $server } con { $host }?
agents-mcp-sign-in-how = Apri la pagina, accedi lì e torna qui. La tua password va solo a quella pagina.
agents-page-done = L’accesso è completato. Puoi chiudere questa scheda.
agents-page-refused = L’accesso è stato rifiutato. Chiudi questa scheda e riprova.
agents-page-stale = Questo non è l’accesso atteso. Chiudi questa scheda e ricomincia.
agents-memory-read = Leggi la nota { $id }
agents-memory-search = Cerca { $query } nelle note
agents-memory-list = Elenca le note
agents-memory-delete = Elimina la nota { $id }
agents-memory-save =
    Conserva una nota per le prossime sessioni in questo progetto:
    { $title }
    { $content }
agents-memory-save-global =
    Conserva una nota per le prossime sessioni in ogni progetto:
    { $title }
    { $content }
agents-skill = Apri la skill { $skill }
agents-skill-file = Leggi { $file } della skill { $skill }
agents-skill-script = Esegue file della skill { $skill } del progetto, che sono nuovi o modificati.
agents-hooks =
    Esegui gli hook del progetto in ciascuno di questi momenti:
    { $commands }
agents-agent = Far lavorare un agente di tipo { $kind }: { $title }
agents-agent-worktree = Lavora in un proprio worktree git, su un nuovo ramo, in .worktrees del repository.
agents-agent-list = Elenca gli agenti avviati
agents-agent-wait = Attendi l’agente { $agent }
agents-agent-tell = Di’ qualcosa all’agente { $agent }
agents-agent-cancel = Annulla l’agente { $agent }
agents-covers-project = In ogni sessione del progetto { $path }, finché non lo revochi.
agents-covers-worktree = Solo per l’agente «{ $agent }» nel suo worktree { $path } e per quelli che avvia.
agents-covers-copy = Solo per questa sessione, nella sua copia { $path }.
agents-covers-peer = Solo per ciò che la sessione «{ $title }» le fa fare.
agents-always-in = { $what }, in { $folders } e nelle cartelle al suo interno
agents-always-rule = Tutto ciò che rientra nella regola { $rule }
agents-always-write = Creare e modificare file
agents-always-exactly = Eseguire esattamente questo in { $dir }: { $command }
agents-always-type = Digitare qualsiasi cosa in questo, eseguito in { $dir }: { $command }
agents-always-command = Eseguire { $command }, con qualsiasi argomento
agents-always-files = Eseguire { $command } su file
agents-always-fetch = Recuperare qualsiasi pagina di { $host }
agents-always-search = Cercare qualsiasi cosa sul web con { $provider } ({ $host })
agents-always-mcp-call = Chiamare { $tool } di { $server } con qualsiasi argomento
agents-always-mcp-read = Leggere qualsiasi cosa da { $server }
agents-always-notes = Conservare, modificare ed eliminare note, di questo progetto e per ogni progetto
agents-always-peer = Dire qualsiasi cosa alla sessione «{ $title }»
agents-always-worktree = Creare worktree git per gli agenti
agents-peers-list = Elencare le altre sessioni del progetto
agents-peers-tell =
    Dire alla sessione «{ $title }»:
    { $text }
agents-search-web = Cercare «{ $query }» sul web con { $provider } ({ $host })
