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
agents-type =
    Type { $text }
    into { $command }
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
agents-mcp-form = { $server } asks: { $question }
agents-mcp-form-agree = { $server } asks whether you agree
agents-mcp-form-none = No answer
agents-mcp-form-wrong = “{ $answer }” does not fit
agents-mcp-form-integer = A whole number
agents-mcp-form-number = A number
agents-mcp-form-email = An email address
agents-mcp-form-uri = An address with its scheme, as https://
agents-mcp-form-date = A day, as 2026-01-31
agents-mcp-form-date-time = A day and time, as 2026-01-31T12:00:00Z
agents-mcp-form-one-of = One of: { $choices }
agents-mcp-form-least = At least { $least }
agents-mcp-form-most = At most { $most }
agents-mcp-form-length-least = At least { $least } characters
agents-mcp-form-length-most = At most { $most } characters
agents-mcp-form-choices-least = Choose at least { $least }
agents-mcp-form-choices-most = Choose at most { $most }
agents-mcp-form-default = { $default } if left empty
agents-mcp-form-optional = May be left empty
agents-mcp-sign-in = Sign in with { $server } at { $host }?
agents-mcp-sign-in-how = Open the page, sign in there and come back. Your password goes to that page alone.
agents-page-done = The sign-in is done. You can close this tab.
agents-page-refused = The sign-in was refused. You can close this tab and try again.
agents-page-stale = This is not the sign-in that is waited for. Close this tab and start again.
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
agents-covers-project = In every session of the project { $path }, until you take it back.
agents-covers-worktree = Only for the agent “{ $agent }” in its worktree { $path }, and for those it starts.
agents-covers-copy = Only for this session, in its copy { $path }.
agents-covers-peer = Only for what the session “{ $title }” has it do.
agents-always-in = { $what }, in { $folders } and the folders in it
agents-always-rule = Everything that goes by the rule { $rule }
agents-always-write = Create and change files
agents-always-exactly = Run exactly this in { $dir }: { $command }
agents-always-type = Type anything into this, run in { $dir }: { $command }
agents-always-command = Run { $command }, whatever arguments it is given
agents-always-files = Run { $command } on files
agents-always-fetch = Fetch any page of { $host }
agents-always-search = Search the web for anything with { $provider } ({ $host })
agents-always-mcp-call = Call { $tool } of { $server } with any arguments
agents-always-mcp-read = Read anything from { $server }
agents-always-notes = Keep, change and delete notes, of this project and for every project
agents-always-peer = Tell the session “{ $title }” anything
agents-always-worktree = Make git worktrees for agents
agents-peers-list = List the other sessions of the project
agents-peers-tell =
    Tell the session “{ $title }”:
    { $text }
agents-search-web = Search the web for “{ $query }” with { $provider } ({ $host })
