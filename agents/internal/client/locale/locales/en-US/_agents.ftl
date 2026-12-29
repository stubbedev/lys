agents-title = Agents
agents-sessions = Projects and sessions
agents-untitled = New session
agents-works = Working
agents-waits = Waits for you
agents-failed = Failed
agents-new = New Session
agents-new-in = New session in { $project }
agents-open-project = Open a Project…
agents-choose-project = Choose the folder of a project
agents-search = Search Sessions
agents-first = Begin the first session
agents-more = Show more
agents-nothing-found = Nothing found
agents-nothing-found-detail = No session has these words in its title.
agents-no-project-open = Open a project
agents-no-project-open-detail = A project is a folder that agents work in. Its sessions are listed here.
agents-none-open = No session is open
agents-none-open-detail = Choose one, or press { $key } to begin one.
agents-lost = The service of the agents does not answer. It is tried again.
agents-read-failed = The sessions could not be read
agents-find-failed = There is no such session
agents-begin-failed = The session could not be begun
agents-no-project = This is not a folder
agents-open-failed = The project could not be opened
agents-try-again = Try Again
agents-undo = Undo
agents-cancel = Cancel
agents-close = Close
agents-shortcuts = Keyboard Shortcuts
agents-keys-sessions = Sessions
agents-keys-window = Window
agents-next-session = Next Session
agents-previous-session = Previous Session
agents-sidebar-toggle = Show or Hide the Sidebar
agents-sidebar-show = Show Sidebar
agents-sidebar-hide = Hide Sidebar
agents-sidebar-close = Close the Sidebar
agents-sidebar-width = Width of the sidebar
agents-next-pane = Next Pane
agents-copy-code = Copy Code
agents-copy-failed = This could not be copied
agents-earlier = Show earlier
agents-earlier-failed = What was said earlier could not be read
agents-thinking = Thinking…
agents-thought = Thought
agents-thought-for = Thought for { $time }
agents-retrying = The model did not answer ({ $why }). It is tried again.
agents-folding = Summing up the beginning of the session to make room
agents-stopped = Stopped
agents-stopped-length = The answer is cut off here: it was as long as one may be.
agents-stopped-declined = The model declined to go on.
agents-stopped-interrupted = Broken off here because the service ended.
agents-peer-said = From the session “{ $session }”
agents-picture = Picture
agents-file = File { $name }
agents-call-runs = running
agents-call-never = did not run
agents-call-denied = denied
agents-call-cancelled = stopped
agents-call-unknown = outcome unknown
agents-call-exit = exit status { $status }
agents-call-empty = There is nothing more to it.
agents-hook-refused = The hook { $hook } refused it: { $text }
agents-hook-halted = The hook { $hook } ended the work: { $text }
agents-hook-told = The hook { $hook } says: { $text }
agents-hook-failed = The hook { $hook } failed: { $text }
agents-conversation = Conversation
agents-rename = Rename
agents-renamed = Renamed to “{ $session }”
agents-delete = Delete
agents-deleted = Deleted “{ $session }”
agents-redo = Redo
agents-undo-failed = This could not be undone
agents-change-failed = This could not be changed
agents-keys-write = Writing
agents-field = Say what is to be done
agents-send = Send
agents-new-line = New Line
agents-stop = Stop
agents-stop-failed = It could not be stopped
agents-send-failed = This was not sent: { $why }
agents-no-model = No model is set up. Add an AI provider in the settings.
agents-model = Model
agents-queued = Waits until the model gets to it
agents-queued-still = Was not sent before the service ended
agents-queued-from = From “{ $session }”: { $text }
agents-go-on = Go On
agents-take-back = Take Back
agents-take-back-failed = This could not be taken back
agents-add-files = Add Files
agents-remove-file = Remove { $name }
agents-too-many-files = No more than { $count } files go with one message.
agents-file-unread = A file could not be read.
agents-offered = Commands and files
agents-offers-failed = What can be put here could not be read.
agents-to-ask = Go to What Is Asked
agents-more-asked = { $count ->
    [one] One more question waits after this one
   *[other] { $count } more questions wait after this one
}
agents-asked-by = The agent “{ $agent }” asks this.
agents-asked-for = The session “{ $session }” asked for this, not you.
agents-ask-run = Run this command?
agents-ask-folder = In the folder { $folder }
agents-ask-change = Change { $path }?
agents-ask-do = Allow this?
agents-ask-questions = Some questions
agents-exact = What exactly it does
agents-diff-none = The text stays as it is.
agents-diff-large = The change is too large to show here: { $added } lines are added and { $removed } removed.
agents-once = Once
agents-always-project = Always for This Project
agents-always-agent = Always for This Agent
agents-always-peer = Always for This Session
agents-always-allows = “{ $button }” allows from now on, without asking:
agents-deny = Deny
agents-answer-failed = The answer did not arrive
agents-answer = Answer
agents-no-answer = Do Not Answer
agents-yes = Yes
agents-no = No
agents-open-page = Open { $host }
agents-allowed = What Is Always Allowed…
agents-allowed-in = Always allowed in { $project }
agents-allowed-none = Nothing yet. What you always allow for this project is listed here.
agents-allowed-failed = What is always allowed could not be read
agents-ask-again = Ask Again
agents-effort = Effort
agents-effort-default = Usual
agents-effort-default-detail = What the model does by itself
agents-effort-none = None
agents-effort-none-detail = Answers at once, for the simplest things
agents-effort-minimal = Minimal
agents-effort-minimal-detail = Fast and cheap, for small changes
agents-effort-low = Low
agents-effort-low-detail = Quick, for tasks that are clear
agents-effort-medium = Medium
agents-effort-medium-detail = Takes some time, good for most work
agents-effort-high = High
agents-effort-high-detail = Slower and costs more, for hard problems
agents-effort-xhigh = Very High
agents-effort-xhigh-detail = Much slower and dearer, for long work
agents-effort-max = Max
agents-effort-max-detail = Slowest and dearest, when nothing else gets there
agents-trash = Recently Deleted
agents-trash-detail = Deleted sessions can be brought back for { $days } days. After that they are gone for good.
agents-trash-when = { $project } · deleted { $time }
agents-bring-back = Bring Back
agents-brought-back = Brought “{ $session }” back
agents-spent = Context and Cost
agents-context-full = Context { $percent }% full
agents-dollars = ${ $amount }
agents-dollars-under = under ${ $amount }
agents-tokens = { $count } tokens
agents-tokens-of = { $count } of { $most } tokens
agents-context = Context
agents-context-detail = What the model reads with each message. When it is nearly full, the beginning of the session is summed up.
agents-cost = Cost so far
agents-cost-detail = With the agents that this session started
agents-read-new = Read
agents-read-again = Read again
agents-read-again-detail = The model still knew it, which costs less
agents-wrote = Written
agents-fold = Sum Up Now
agents-fold-failed = The session could not be summed up
agents-review = Review…
agents-review-project = What the Project Brings…
agents-review-failed = What the project brings could not be read
agents-brings = This project brings { $what }. None of it is used until you trust the project.
agents-brings-changed = This has changed since you trusted the project: { $what }.
agents-brings-hooks = { $count ->
    [one] { $count } hook
   *[other] { $count } hooks
}
agents-brings-servers = { $count ->
    [one] { $count } MCP server
   *[other] { $count } MCP servers
}
agents-brings-commands = { $count ->
    [one] { $count } command
   *[other] { $count } commands
}
agents-brings-skills = { $count ->
    [one] { $count } skill
   *[other] { $count } skills
}
agents-brings-agents = { $count ->
    [one] { $count } kind of agent
   *[other] { $count } kinds of agent
}
agents-brings-hook = Hook { $name }
agents-brings-server = MCP server { $name }
agents-brings-command = Command { $name }
agents-brings-skill = Skill { $name }
agents-brings-agent = Agent { $name }
agents-brings-nothing = This project brings no hooks, MCP servers or commands.
agents-brings-problem = This cannot be used: { $why }
agents-brings-long = This is too long to show here. Open the file to read it.
agents-trust-ask = Trust { $project }?
agents-trusted = You trust { $project }
agents-trust-means = Once trusted, its hooks and MCP servers run as you, without asking. The rest is what agents are told. If any of it changes, you are asked again. A session that has begun gets no new MCP servers.
agents-trust = Trust This Project
agents-trust-end = Stop Trusting
agents-trust-not = Do Not Trust
agents-trusts = { $project } is trusted
agents-trusts-not = { $project } is no longer trusted
agents-trust-stale = The project changed since you looked at it
agents-go-back = Go Back…
agents-go-back-here = Go Back to Before This…
agents-only-files = Files only
agents-back-choose = Go back to before which message?
agents-back-earlier = For older messages, press “Show earlier” over the conversation first.
agents-back-failed = The session could not go back
agents-back-busy = The session or another one in this project is at work
agents-back-both = The conversation and the files
agents-back-conversation = Only the conversation
agents-back-files = Only the files
agents-back-ask = Go back to before “{ $text }”?
agents-back-drops = What was said from there on goes away, and your message is in the field again.
agents-back-undo = You can undo this.
agents-back-undone = Undo Going Back
agents-back-do = Go Back
agents-went-back = Went back to before “{ $text }”
agents-back-created = { $path } comes back
agents-back-changed = { $path } is changed back
agents-back-deleted = { $path } is deleted
agents-back-by-other = { $change }, not by this session
agents-back-not-kept = The files were not kept at that time, so only the conversation goes back.
agents-back-same = The files of the project are as they were then.
agents-back-count = { $count ->
    [one] { $count } file of the project changes:
   *[other] { $count } files of the project change:
}
agents-back-others = { $count ->
    [one] { $count } of them was last written by you or another program, not by this session.
   *[other] { $count } of them were last written by you or another program, not by this session.
}
agents-back-more = and { $count } more
agents-back-stays = This cannot be taken back: what commands did, files outside the project and files that git ignores.
agents-back-left = { $count ->
    [one] { $count } file was written in the meantime and stays as it is: { $files }
   *[other] { $count } files were written in the meantime and stay as they are: { $files }
}
agents-more-actions = More Actions
agents-add = Add Files, Commands and More
agents-add-mention = Mention a File of the Project
agents-add-command = Run a Command
agents-changes = Changes
agents-approvals = When it asks
agents-approvals-rules = Ask First
agents-approvals-rules-detail = Asks before it runs or changes what you have not allowed
agents-approvals-all = Never Ask
agents-approvals-all-detail = Runs and changes everything without asking, but what your rules deny
agents-tokens-thousands = { $count }k tokens
agents-did-run =
    { $count ->
        [one] ran one command
       *[other] ran { $count } commands
    }
agents-did-read =
    { $count ->
        [one] read one file
       *[other] read { $count } files
    }
agents-did-search =
    { $count ->
        [one] searched once
       *[other] searched { $count } times
    }
agents-did-edit =
    { $count ->
        [one] edited one file
       *[other] edited { $count } files
    }
agents-did-fetch =
    { $count ->
        [one] opened one page
       *[other] opened { $count } pages
    }
agents-did-other =
    { $count ->
        [one] took one step
       *[other] took { $count } steps
    }
