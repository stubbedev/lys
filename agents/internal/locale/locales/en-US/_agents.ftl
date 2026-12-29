agents-read = Read { $path }
agents-write = Write { $path }
agents-edit = Edit { $path }
agents-list = List the files in { $path }
agents-search = Search for { $pattern } in { $path }
agents-run = Run { $command }
agents-run-in =
    Run { $command }
    in { $dir }
agents-ask = Ask: { $questions }
agents-steps = Update the steps
agents-jobs-list = List the background jobs
agents-jobs-wait = Wait for the background jobs
agents-jobs-read-one = Read the output of { $job }
agents-jobs-wait-one = Wait for { $job }
agents-jobs-stop-one = Stop { $job }
agents-fetch = Fetch { $url }
agents-fetch-local =
    Fetch { $url }
    from your own machine or network
agents-lsp = Ask { $server } about { $path }
agents-lsp-start =
    Start the language server { $server } in { $dir }
    for { $path }. It may run code of the project.
agents-lsp-rename =
    Rename { $symbol } to { $name } in
    { $paths }
agents-mcp-start =
    Start the MCP server { $server } of the project:
    { $command }
agents-mcp-servers = List the MCP servers
agents-mcp-tools = List the tools of { $server }
agents-mcp-call =
    Call { $tool } of { $server } with
    { $arguments }
agents-mcp-resources = List the resources of { $server }
agents-mcp-read = Read { $uri } from { $server }
agents-memory-read = Read the note { $id }
agents-memory-search = Search the notes for { $query }
agents-memory-list = List the notes
agents-memory-delete = Delete the note { $id }
agents-memory-save =
    Keep a note for later sessions in this project:
    { $title }
    { $content }
agents-memory-save-global =
    Keep a note for later sessions in every project:
    { $title }
    { $content }
agents-skill = Open the skill { $skill }
agents-skill-file = Read { $file } of the skill { $skill }
agents-skill-script = It runs files of the skill { $skill } of the project, which are new or changed.
agents-hooks =
    Run the hooks of the project at each such moment:
    { $commands }
agents-agent = Have an agent of the kind { $kind } work: { $title }
agents-agent-worktree = It works in a git worktree of its own, on a new branch, in .worktrees of the repository.
agents-agent-list = List the agents it started
agents-agent-wait = Wait for the agent { $agent }
agents-agent-tell = Tell the agent { $agent } something
agents-agent-cancel = Cancel the agent { $agent }
agents-covers-session = Allowed for the session, it holds for the session and its agents.
agents-covers-worktree = Allowed for the session, it holds only for the agent “{ $agent }” in its worktree { $path }, and for those it starts.
agents-covers-peer = Allowed for the session, it holds only for what the session “{ $title }” has it do.
agents-peers-list = List the other sessions of the project
agents-peers-tell =
    Tell the session “{ $title }”:
    { $text }
agents-search-web = Search the web for “{ $query }” with { $provider } ({ $host })
