agents-title = Agents
agents-sessions = Projects and sessions
agents-untitled = New session
agents-works = Working
agents-waits = Waiting for you
agents-failed = Failed
agents-finished = Finished
agents-new = New Session
agents-new-in = New session in { $project }
agents-open-project = Open a Project…
agents-choose-project = Choose the folder of a project
agents-search = Search Sessions
agents-first = Start the first session
agents-more = Show more
agents-nothing-found = Nothing found
agents-nothing-found-detail = No session has these words in its title.
agents-no-project-open = Open a project
agents-no-project-open-detail = A project is a folder that agents work in. Its sessions are listed here.
agents-none-open = No session is open
agents-none-open-detail = Choose one, or press { $key } to start one.
agents-lost = The agents service is not answering. Trying again…
agents-read-failed = Could not load the sessions
agents-find-failed = This session does not exist
agents-begin-failed = Could not start a session
agents-no-project = This is not a folder
agents-open-failed = Could not open the project
agents-try-again = Try Again
agents-undo = Undo
agents-cancel = Cancel
agents-close = Close
agents-open = Open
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
agents-copy-failed = Could not copy this
agents-earlier = Show Earlier Messages
agents-earlier-failed = Could not load the earlier messages
agents-thinking = Thinking…
agents-thought = Thought
agents-thought-for = Thought for { $time }
agents-retrying = The model did not answer ({ $why }). Trying again…
agents-folding = Summarizing the start of the session to make room
agents-stopped = Stopped
agents-stopped-length = The answer was cut off here: it reached the length limit.
agents-stopped-declined = The model declined to continue.
agents-stopped-interrupted = Interrupted here because the service stopped.
agents-peer-said = From the session “{ $session }”
agents-picture = Picture
agents-file = File { $name }
agents-call-runs = running
agents-call-never = did not run
agents-call-denied = denied
agents-call-cancelled = stopped
agents-call-unknown = outcome unknown
agents-call-exit = exit status { $status }
agents-call-empty = No output.
agents-ran-by-user = run by you
agents-hook-refused = The hook { $hook } refused it: { $text }
agents-hook-halted = The hook { $hook } stopped the work: { $text }
agents-hook-told = The hook { $hook } says: { $text }
agents-hook-failed = The hook { $hook } failed: { $text }
agents-conversation = Conversation
agents-rename = Rename
agents-renamed = Renamed to “{ $session }”
agents-delete = Delete
agents-deleted = Deleted “{ $session }”
agents-redo = Redo
agents-undo-failed = Could not undo this
agents-change-failed = Could not change this
agents-keys-write = Writing
agents-field = Message
agents-send = Send
agents-new-line = New Line
agents-stop = Stop
agents-stop-failed = Could not stop it
agents-send-failed = Not sent: { $why }
agents-no-model = No model is set up. Add an AI provider in the settings.
agents-model = Model
agents-queued = Queued until the model gets to it
agents-queued-still = Not sent: the service stopped first
agents-queued-from = From “{ $session }”: { $text }
agents-go-on = Continue
agents-take-back = Take Back
agents-take-back-failed = Could not take this back
agents-add-files = Add Files
agents-remove-file = Remove { $name }
agents-too-many-files = A message takes up to { $count } files.
agents-file-unread = Could not read a file.
agents-offered = Commands and files
agents-offers-failed = Could not load the commands and files.
agents-to-ask = Go to the Question
agents-more-asked = { $count ->
    [one] One more question is waiting
   *[other] { $count } more questions are waiting
}
agents-asked-by = The agent “{ $agent }” is asking.
agents-asked-for = The session “{ $session }” asked for this, not you.
agents-ask-run = Run this command?
agents-ask-folder = In { $folder }
agents-ask-change = Change { $path }?
agents-ask-do = Allow this?
agents-ask-questions = A few questions
agents-ask-password = A program asks for a password
agents-ask-password-about = What you type does not show and goes to this program alone. The agent never sees it.
agents-ask-password-guessed = This is a guess. If the program asks for no password, the agent can type here itself.
agents-no-password = Not a Password
agents-exact = Exactly what it does
agents-diff-none = The text stays as it is.
agents-diff-large = The change is too large to show here: { $added } lines added and { $removed } removed.
agents-once = Allow Once
agents-always-project = Always for This Project
agents-always-agent = Always for This Agent
agents-always-peer = Always for This Session
agents-always-allows = “{ $button }” allows from now on, without asking:
agents-deny = Deny
agents-answer-failed = Could not send the answer
agents-answer = Answer
agents-no-answer = Skip
agents-yes = Yes
agents-no = No
agents-open-page = Open { $host }
agents-allowed = Always Allowed…
agents-allowed-in = Always allowed in { $project }
agents-allowed-none = Nothing yet. What you always allow for this project is listed here.
agents-allowed-failed = Could not load what is always allowed
agents-ask-again = Ask Again
agents-effort = Effort
agents-effort-default = Default
agents-effort-default-detail = What the model does on its own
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
agents-effort-xhigh-detail = Much slower and more expensive, for long work
agents-effort-max = Max
agents-effort-max-detail = Slowest and most expensive, when nothing else gets there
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
agents-context-detail = What the model reads with each message. When it is nearly full, the start of the session is summarized.
agents-cost = Cost So Far
agents-cost-detail = Including the agents that this session started
agents-cost-unknown = Unknown
agents-cost-unknown-detail = lys does not know the price of every model of this session. You can enter it with the provider in Settings.
agents-cost-flat = No charge by the token
agents-cost-over = over { $cost }
agents-read-new = Read
agents-read-again = Read from cache
agents-read-again-detail = The model still remembered it, which costs less
agents-wrote = Written
agents-fold = Summarize Now
agents-fold-failed = Could not summarize the session
agents-review = Review…
agents-review-project = What Comes with the Project…
agents-review-failed = Could not load what comes with the project
agents-brings = This project comes with { $what }. None of it is used until you trust the project.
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
agents-brings-nothing = This project comes with no hooks, MCP servers or commands.
agents-brings-problem = This cannot be used: { $why }
agents-brings-long = This is too long to show here. Open the file to read it.
agents-trust-ask = Trust { $project }?
agents-trusted = You trust { $project }
agents-trust-means = Once trusted, its hooks and MCP servers run as you, without asking. The rest is what agents are told. If any of it changes, you are asked again. A session that has begun gets no new MCP servers.
agents-trust = Trust This Project
agents-trust-end = Stop Trusting
agents-trust-not = Don’t Trust
agents-trusts = { $project } is trusted
agents-trusts-not = { $project } is no longer trusted
agents-trust-stale = The project changed since you looked at it
agents-go-back = Go Back…
agents-go-back-here = Go Back to Before This…
agents-only-files = Files only
agents-back-choose = Go back to before which message?
agents-back-earlier = For older messages, press “Show Earlier Messages” above the conversation first.
agents-back-failed = Could not go back
agents-back-busy = This session or another one in the project is working
agents-back-both = The conversation and the files
agents-back-conversation = The conversation only
agents-back-files = The files only
agents-back-ask = Go back to before “{ $text }”?
agents-back-drops = Everything from there on goes away, and your message is back in the field.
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
agents-back-stays = This cannot be undone: what commands did, files outside the project and files that git ignores.
agents-back-left = { $count ->
    [one] { $count } file was written in the meantime and stays as it is: { $files }
   *[other] { $count } files were written in the meantime and stay as they are: { $files }
}
agents-editor = Write in Your Editor
agents-editor-none = Set $VISUAL or $EDITOR to write in an editor
agents-editor-failed = Could not take the text from your editor
agents-find = Find in Conversation
agents-find-nth = { $nth } of { $count }
agents-find-before = Earlier
agents-find-after = Later
agents-more-actions = More Actions
agents-add = Add Files, Commands and More
agents-add-mention = Mention a File
agents-add-command = Run a Command
agents-changes = Changes
agents-approvals = When to ask
agents-approvals-rules = Ask First
agents-approvals-rules-detail = Asks before commands, and before changes your rules ask about
agents-approvals-all = Never Ask
agents-approvals-all-detail = Runs and changes anything without asking, except what your rules deny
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
agents-field-new = Ask for a change in { $project }, or about it
agents-field-goes-on = Reply…
agents-new-ask = What shall we do in { $project }?
agents-new-project = Project: { $project }
agents-recent = Recent
agents-folded = { $count ->
    [one] { $count } session
   *[other] { $count } sessions
}
agents-fold-project = Fold or Unfold the Project
agents-copy = Copy
agents-copy-message = Copy Message
agents-open-picture = Open Picture
agents-open-picture-failed = Could not open the picture
agents-always-what = What does “{ $button }” allow?
agents-approvals-edits = Edit Freely
agents-approvals-edits-detail = Never asks before it changes files in the project; commands still ask
agents-never-ask = Never ask in this session?
agents-never-ask-means = Agents in { $project } may run any command and change any file you can, without asking.
agents-never-ask-ends = What your rules deny stays denied. This holds for this session only.
agents-place = Where it works
agents-place-project = In { $project }
agents-place-project-detail = Changes your files as it goes
agents-place-copy = In a Copy
agents-place-copy-detail = Your files stay as they are until you bring its changes over
agents-place-from = What the copy begins with
agents-place-now = As It Is Now
agents-place-now-on = { $branch }, As It Is Now
agents-place-now-detail = With what you have not committed
agents-copy-on = Works in a copy, on { $branch }
agents-copy-bring = Bring Changes Over
agents-copy-open = Open the Folder
agents-copy-drop = Throw the Copy Away…
agents-copy-keep = Keep It
agents-copy-brought = { $count ->
    [one] { $count } file brought over to { $project }
   *[other] { $count } files brought over to { $project }
}
agents-copy-nothing = { $project } has all of it already
agents-copy-clashes = Nothing was brought over
agents-copy-clashes-means = These files changed in the copy and in { $project }, in the same places. Ask for them to be merged in the copy, or change them yourself:
agents-copy-bring-failed = Could not bring the changes over
agents-copy-busy = The session is working
agents-copy-look-failed = Could not look at the copy
agents-copy-stale = The copy changed since you looked at it
agents-copy-drop-failed = Could not throw the copy away
agents-copy-dropped = The copy is gone, and the session goes on in { $project }
agents-copy-drop-ask = Throw the copy away?
agents-copy-files = { $count ->
    [one] { $count } changed file is only in the copy:
   *[other] { $count } changed files are only in the copy:
}
agents-copy-commits = { $count ->
    [one] { $count } commit is only in the copy:
   *[other] { $count } commits are only in the copy:
}
agents-copy-ignored = Files that git ignores go too:
agents-copy-drop-means = This cannot be undone. The conversation stays.
agents-copy-drop-do = Throw Away
agents-clear = Clear
agents-choose = Choose
agents-copied = Copied
agents-scroll = Scroll
agents-models-failed = Could not load the models
agents-question-of = Question { $nth } of { $count }
agents-goal = Goal…
agents-goal-clear = Clear Goal
agents-goal-ask = What should this session reach?
agents-goal-means = The agent works until this is reached. Each time it is done, a model checks the goal, up to { $count } times after your last message, and says what is missing.
agents-goal-set = Set Goal
agents-goal-not-set = Could not set the goal
agents-goal-not-cleared = Could not clear the goal
agents-goal-line = Goal: { $goal }
agents-goal-open = Not reached yet
agents-goal-met = Reached
agents-goal-asks = Stopped: it needs you
agents-goal-cancelled = Stopped by you
agents-goal-failed = Stopped by an error
agents-goal-spent = Stopped: still not reached
agents-goal-unjudged = Stopped: the goal could not be checked
agents-goal-resumes = Your next message has it go on.
agents-goal-rounds = { $count ->
    [one] checked once
   *[other] checked { $count } times
}
agents-judging = Checking the goal
