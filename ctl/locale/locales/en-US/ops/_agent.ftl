### lysctl agent

agent-service = the coding agents
agent-summary = The sessions of the coding agents and their models
agent-param-session = The id of a session, or the beginning of one
agent-unknown = unknown
agent-label-session = Session
agent-label-title = Title
agent-label-project = Project
agent-label-model = Model
agent-label-changed = Changed
agent-label-cost = Cost
agent-label-window = Context
agent-label-output = Longest answer
agent-label-reads = A million read
agent-label-writes = A million written
agent-by-user = You
agent-by-agent = Agent
agent-by-session = Another session
agent-empty = There are no sessions.
agent-models-empty = There are no models. Add a provider in Settings.
agent-error-limit = there cannot be fewer than none
agent-error-none-deleted = no deleted session has the id { $name }
agent-error-several-deleted =
    { $count ->
       *[other] { $count } deleted sessions have an id that begins with { $name }
    }

## run
agent-run = Ask an agent, and print what it answers
agent-run-help = It works in the project of a folder, in a new session unless one is named. A call that needs an approval is denied in a new session, since nobody is there to answer. What the tools do is told on standard error. Ctrl+C stops it.
agent-run-prompt = What to ask
agent-run-input = What goes along with it, such as a diff
agent-run-project = The folder to work in, the current one when left out
agent-run-session = The id of a session to go on with, or the beginning of one
agent-run-model = The model to ask, as provider/model
agent-run-small-model = The model that writes titles and summaries, as provider/model
agent-run-effort = How much the model thinks
agent-run-quiet = Print only the last answer
agent-run-approve-all = Allow every tool call without asking, whatever the settings say; what your rules deny stays denied
agent-run-example-1 = Ask about the project in this folder
agent-run-example-2 = Have a message written about what git diff prints, piped to it
agent-run-waits = waits for an approval: { $action }
agent-error-model = { $value } is no model: write it as provider/model
agent-error-no-prompt = there is no prompt
agent-error-session-project = a session has a project already, so no other can be given

## list
agent-list = List the sessions, the last changed first
agent-list-project = The folder of the only project to list
agent-list-limit = How many to list at most

## show
agent-show = Print what was said in a session

## rename
agent-rename = Give a session another title
agent-rename-title = The title it is to have

## stop
agent-stop = Stop what a session is doing
agent-stop-help = The prompts that wait in it are dropped.

## delete
agent-delete = Delete a session
agent-delete-help = lysctl agent restore brings it back for 30 days.

## restore
agent-restore = Bring a deleted session back

## models
agent-models = List the models that a session may use
agent-models-help = What a model costs is for a million tokens, in US dollars.

## watch
agent-watch = Print the sessions, now and when they change
